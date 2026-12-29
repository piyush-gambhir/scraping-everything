import {
  ApiError,
  ConnectionError,
  ProtocolError,
  ScrapeClientError,
  TimeoutError,
} from "./errors.ts";
import { parseLines } from "./ndjson.ts";
import { type LineSorter, ResultStream } from "./stream.ts";
import type {
  BatchItem,
  BatchRequest,
  CrawlItem,
  CrawlRequest,
  CrawlSummary,
  DefaultFormats,
  ExtractRequest,
  ExtractResult,
  Format,
  FreshRequest,
  MapRequest,
  MapResult,
  PageUnchanged,
  ScrapeRequest,
  ScrapeResult,
} from "./types.ts";

export type Path =
  "/v1/scrape" | "/v1/extract" | "/v1/map" | "/v1/crawl" | "/v1/batch";

/** What the AWS Lambda function takes as its event, plus a signal to stop early. */
export interface TransportCall {
  path: Path;
  body: object;
  signal: AbortSignal;
}

/**
 * Carries a request some other way than HTTP. Send `{ path, body }` and return the decoded JSON.
 * For `/v1/crawl` and `/v1/batch` that is an array with what the HTTP API would send line by line.
 */
export type Transport = (call: TransportCall) => Promise<unknown>;

export interface HttpOptions {
  /** Where `scrape serve` listens, for example `http://127.0.0.1:8080`. */
  baseUrl: string;
  /** The value of `SCRAPE_TOKEN`, if the engine has one. */
  token?: string;
  /** Used instead of the global `fetch`. */
  fetch?: (url: string, init: RequestInit) => Promise<Response>;
  /** Extra headers for the engine itself. Headers for the page go in the request. */
  headers?: Record<string, string>;
  transport?: undefined;
}

export interface TransportOptions {
  transport: Transport;
}

export type ClientOptions = (HttpOptions | TransportOptions) & {
  /** How often to try again after a 429 or a failed connection. Default 2. Never used by `extract`. */
  maxRetries?: number;
};

export interface CallOptions {
  /** Stops the call, and the work behind it. */
  signal?: AbortSignal;
  /**
   * How long this client waits, in milliseconds, for each try. For `crawl` and `batch` it is the
   * longest silence between two lines. `0` waits forever. The engine has its own `timeout_ms`.
   */
  timeout?: number;
  /** Overrides the client's `maxRetries`. `extract` only tries again if you set this. */
  maxRetries?: number;
}

const READ_MS = 30_000;
/** Time for the engine to queue the read and send the answer, on top of the read itself. */
const GRACE_MS = 15_000;
const MODEL_MS = 120_000;
const MAP_MS = 120_000;
const SILENCE_MS = 300_000;

const MAX_WAIT_MS = 30_000;

export class ScrapeClient {
  readonly #options: ClientOptions;

  constructor(options: ClientOptions) {
    if (!options.transport && !options.baseUrl)
      throw new TypeError("Give the client a baseUrl or a transport.");
    this.#options = options;
  }

  /**
   * Reads one page. A page that cannot be read comes back with `ok: false`. With `if_hash`,
   * `etag` or `last_modified`, one that is still the same comes back with `unchanged: true` and without content.
   */
  scrape<const F extends readonly Format[] = DefaultFormats>(
    request: FreshRequest<F>,
    options?: CallOptions,
  ): Promise<ScrapeResult<F>>;
  scrape<const F extends readonly Format[] = DefaultFormats>(
    request: ScrapeRequest<F>,
    options?: CallOptions,
  ): Promise<ScrapeResult<F> | PageUnchanged>;
  scrape(
    request: ScrapeRequest,
    options: CallOptions = {},
  ): Promise<ScrapeResult | PageUnchanged> {
    const timeout = (request.timeout_ms ?? READ_MS) + GRACE_MS;
    return this.#call("/v1/scrape", request, options, timeout);
  }

  /**
   * Reads one page and fills in your JSON Schema with a model. `T` is the type you expect; the
   * engine checks the data against the schema. It costs money, so it is not tried again by default.
   */
  extract<T = unknown>(
    request: ExtractRequest,
    options: CallOptions = {},
  ): Promise<ExtractResult<T>> {
    const timeout = (request.timeout_ms ?? READ_MS) + GRACE_MS + MODEL_MS;
    const maxRetries = options.maxRetries ?? 0;
    return this.#call(
      "/v1/extract",
      request,
      { ...options, maxRetries },
      timeout,
    );
  }

  /** Lists the addresses of a site. */
  map(request: MapRequest, options: CallOptions = {}): Promise<MapResult> {
    return this.#call("/v1/map", request, options, MAP_MS);
  }

  /** Follows links from one page. Yields each page as it is read; `summary` is set at the end. */
  crawl<const F extends readonly Format[] = DefaultFormats>(
    request: CrawlRequest<F>,
    options: CallOptions = {},
  ): ResultStream<CrawlItem<F>, CrawlSummary> {
    return this.#stream("/v1/crawl", request, options, upToSummary());
  }

  /** Reads a list of pages. Yields them as they finish, so use `index` to match them to `urls`. */
  batch<const F extends readonly Format[] = DefaultFormats>(
    request: BatchRequest<F>,
    options: CallOptions = {},
  ): ResultStream<BatchItem<F>> {
    return this.#stream(
      "/v1/batch",
      request,
      options,
      everyItem(request.urls.length),
    );
  }

  async #call<T>(
    path: Path,
    body: object,
    options: CallOptions,
    timeout: number,
  ): Promise<T> {
    return this.#retry(options, async () => {
      const watch = new Watch(options.timeout ?? timeout, options.signal);
      try {
        const answer = await watch.race(this.#send(path, body, watch.signal));
        const value = answer.response
          ? parseJson(await watch.race(answer.response.text()))
          : answer.value;
        return value as T;
      } catch (error) {
        throw watch.explain(error);
      } finally {
        watch.stop();
      }
    });
  }

  #stream<T, S>(
    path: Path,
    body: object,
    options: CallOptions,
    sort: LineSorter<T, S>,
  ): ResultStream<T, S> {
    return new ResultStream<T, S>(
      (closed) =>
        this.#lines(path, body, {
          ...options,
          signal: options.signal
            ? AbortSignal.any([options.signal, closed])
            : closed,
        }),
      sort,
    );
  }

  async *#lines(
    path: Path,
    body: object,
    options: CallOptions,
  ): AsyncGenerator<unknown, void, void> {
    const { watch, answer } = await this.#retry(options, async () => {
      const watch = new Watch(options.timeout ?? SILENCE_MS, options.signal);
      try {
        const answer = await watch.race(this.#send(path, body, watch.signal));
        return { watch, answer };
      } catch (error) {
        watch.stop();
        throw watch.explain(error);
      }
    });

    try {
      if (answer.response) {
        if (answer.response.body) {
          for await (const line of parseLines(watch.read(answer.response.body))) {
            watch.stop();
            yield line;
            watch.start();
          }
        }
      } else {
        watch.stop();
        if (!Array.isArray(answer.value))
          throw new ProtocolError(
            `The transport must return a list for ${path}.`,
          );
        yield* answer.value;
      }
    } catch (error) {
      throw watch.explain(error);
    } finally {
      // Ends the request if the caller left early. After a full read there is nothing to end.
      watch.stop();
      watch.abort();
    }
  }

  /** One try. */
  async #send(path: Path, body: object, signal: AbortSignal): Promise<Answer> {
    if (this.#options.transport) {
      const value = await this.#options.transport({ path, body, signal });
      const error = refusal(value);
      if (error) throw error;
      return { value };
    }

    const { baseUrl, token, headers } = this.#options;
    const send = this.#options.fetch ?? fetch;
    const allHeaders = new Headers(headers);
    allHeaders.set("content-type", "application/json");
    if (token) allHeaders.set("authorization", `Bearer ${token}`);
    const response = await send(baseUrl.replace(/\/+$/, "") + path, {
      method: "POST",
      headers: allHeaders,
      body: JSON.stringify(body),
      signal,
    });
    if (!response.ok) throw await apiError(response);
    return { response };
  }

  async #retry<T>(options: CallOptions, attempt: () => Promise<T>): Promise<T> {
    const most = options.maxRetries ?? this.#options.maxRetries ?? 2;
    for (let tries = 0; ; tries++) {
      try {
        return await attempt();
      } catch (error) {
        const wait = this.#waitBefore(error, tries);
        if (tries >= most || wait === undefined) throw error;
        await sleep(wait, options.signal);
      }
    }
  }

  /** How long to wait before trying again, or nothing if that would not help. */
  #waitBefore(error: unknown, tries: number): number | undefined {
    const backoff = 500 * 2 ** tries * (0.5 + Math.random() / 2);
    if (error instanceof ApiError && error.status === 429) {
      const wait = error.retryAfterMs ?? backoff;
      return wait <= MAX_WAIT_MS ? wait : undefined;
    }
    // A transport such as the AWS SDK has retries of its own.
    if (error instanceof ConnectionError && !this.#options.transport)
      return Math.min(backoff, MAX_WAIT_MS);
    return undefined;
  }
}

/** An open HTTP response, or the value a transport returned. */
type Answer =
  | { response: Response; value?: undefined }
  | { response?: undefined; value: unknown };

/** The clock and the off switch of one try. */
class Watch {
  readonly signal: AbortSignal;
  readonly #own = new AbortController();
  readonly #caller: AbortSignal | undefined;
  readonly #timeout: number;
  #timer: ReturnType<typeof setTimeout> | undefined;
  #late = false;

  constructor(timeout: number, caller?: AbortSignal) {
    this.#timeout = timeout;
    this.#caller = caller;
    this.signal = caller
      ? AbortSignal.any([caller, this.#own.signal])
      : this.#own.signal;
    this.start();
  }

  start() {
    clearTimeout(this.#timer);
    if (this.#timeout <= 0) return;
    this.#timer = setTimeout(() => {
      this.#late = true;
      this.#own.abort();
    }, this.#timeout);
  }

  /** Stops the clock. */
  stop() {
    clearTimeout(this.#timer);
  }

  abort() {
    this.#own.abort();
  }

  /** Settles with the promise, or as soon as the signal fires, even if the other side ignores it. */
  race<T>(promise: Promise<T>): Promise<T> {
    const { signal } = this;
    return new Promise<T>((resolve, reject) => {
      const stop = () => reject(signal.reason);
      if (signal.aborted) stop();
      signal.addEventListener("abort", stop, { once: true });
      promise
        .then(resolve, reject)
        .finally(() => signal.removeEventListener("abort", stop));
    });
  }

  /** Reads a body chunk by chunk. The clock only runs while waiting for the engine. */
  async *read(
    body: ReadableStream<Uint8Array>,
  ): AsyncGenerator<Uint8Array, void, void> {
    const reader = body.getReader();
    try {
      while (true) {
        const { done, value } = await this.race(reader.read());
        if (done) return;
        yield value;
      }
    } finally {
      this.stop();
      reader.cancel().catch(() => {});
    }
  }

  /** Says what really went wrong: an abort looks the same whoever caused it. */
  explain(error: unknown): unknown {
    if (this.#caller?.aborted) return this.#caller.reason;
    if (this.#late)
      return new TimeoutError(
        `The engine did not answer within ${this.#timeout} ms.`,
      );
    if (error instanceof ScrapeClientError) return error;
    return new ConnectionError("The engine could not be reached.", {
      cause: error,
    });
  }
}

/** The Lambda function has no HTTP status, so it answers a refusal with `{ status, error }`. */
function refusal(answer: unknown): ApiError | undefined {
  if (!isObject(answer) || "ok" in answer) return undefined;
  const { status, error } = answer;
  if (typeof status !== "number" || !isObject(error)) return undefined;
  return new ApiError(String(error.message), {
    status,
    code: String(error.code),
  });
}

async function apiError(response: Response): Promise<ApiError> {
  const after = retryAfter(response.headers.get("retry-after"));
  const text = await response.text();
  let error: { code?: string; message?: string } | undefined;
  try {
    error = JSON.parse(text)?.error;
  } catch {
    // A proxy in front of the engine may answer with something else.
  }
  return new ApiError(
    error?.message ?? `The engine answered with HTTP ${response.status}.`,
    { status: response.status, code: error?.code, retryAfterMs: after },
  );
}

/** Seconds or a date, as HTTP allows. */
function retryAfter(value: string | null): number | undefined {
  if (!value) return undefined;
  const seconds = Number(value);
  if (Number.isFinite(seconds)) return Math.max(0, seconds * 1000);
  const date = Date.parse(value);
  return Number.isNaN(date) ? undefined : Math.max(0, date - Date.now());
}

function parseJson(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch (cause) {
    throw new ProtocolError("The answer is not JSON.", { cause });
  }
}

function sleep(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) return reject(signal.reason);
    const stop = () => {
      clearTimeout(timer);
      reject(signal?.reason);
    };
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", stop);
      resolve();
    }, ms);
    signal?.addEventListener("abort", stop, { once: true });
  });
}

/** A batch is complete when every address has a line. */
function everyItem<T>(expected: number): LineSorter<T, undefined> {
  const seen = new Set<number>();
  return {
    line(line) {
      const index = isObject(line) ? line.index : undefined;
      if (
        typeof index !== "number" ||
        !Number.isInteger(index) ||
        index < 0 ||
        index >= expected ||
        seen.has(index)
      )
        throw new ProtocolError("Invalid or repeated batch index.");
      seen.add(index);
      return { result: line as T };
    },
    end() {
      if (seen.size < expected)
        throw new ProtocolError(
          `The stream ended after ${seen.size} of ${expected} pages.`,
        );
    },
  };
}

/** A crawl is complete when its last line, the summary, has arrived. */
function upToSummary<T>(): LineSorter<T, CrawlSummary> {
  let complete = false;
  let pages = 0;
  return {
    line(line) {
      if (complete)
        throw new ProtocolError("The crawl continued after its summary.");
      if (!isObject(line)) throw new ProtocolError("Invalid crawl result.");
      if (!("summary" in line)) {
        pages++;
        return { result: line as T };
      }
      const summary = line.summary;
      if (!isObject(summary) || summary.pages !== pages)
        throw new ProtocolError("The crawl summary has the wrong page count.");
      complete = true;
      return { summary: line.summary as CrawlSummary };
    },
    end() {
      if (!complete)
        throw new ProtocolError("The stream ended before its summary.");
    },
  };
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}
