import assert from "node:assert/strict";
import { once } from "node:events";
import {
  createServer,
  type IncomingMessage,
  type ServerResponse,
} from "node:http";
import type { AddressInfo } from "node:net";
import { test, type TestContext } from "node:test";
import { setTimeout as delay } from "node:timers/promises";

import {
  ApiError,
  ConnectionError,
  ProtocolError,
  ScrapeClient,
  TimeoutError,
  type ClientOptions,
  type HttpOptions,
} from "../src/index.ts";

type Handler = (
  request: IncomingMessage & { json: any },
  response: ServerResponse,
) => unknown;

/** An engine that answers as the test says, and a client for it. */
async function engine(
  t: TestContext,
  handler: Handler,
  options: Partial<HttpOptions> & { maxRetries?: number } = {},
) {
  const calls: { path: string; body: any; headers: any }[] = [];
  const server = createServer(async (request, response) => {
    let text = "";
    for await (const chunk of request) text += chunk;
    const json = JSON.parse(text);
    calls.push({ path: request.url!, body: json, headers: request.headers });
    await handler(Object.assign(request, { json }), response);
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => {
    server.closeAllConnections();
    server.close();
  });
  const baseUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  return { calls, client: new ScrapeClient({ baseUrl, ...options }) };
}

const page = (url: string, more: object = {}) => ({
  ok: true,
  url,
  final_url: url,
  status: 200,
  content_type: "text/html",
  engine: "http",
  fetched_at: "2026-12-28T09:30:00Z",
  truncated: false,
  cached: false,
  unchanged: false,
  markdown: "# Hi",
  metadata: { noindex: false },
  warnings: [],
  attempts: [],
  usage: { duration_ms: 1, bytes: 1, proxy_bytes: 0 },
  error: null,
  ...more,
});
const summary = {
  pages: 1,
  ok: 1,
  failed: 0,
  found: 1,
  limit_reached: false,
  duration_ms: 5,
  bytes: 1,
  proxy_bytes: 0,
};
const line = (value: unknown) => `${JSON.stringify(value)}\n`;
const reply = (
  response: ServerResponse,
  status: number,
  body: unknown,
  headers = {},
) => response.writeHead(status, headers).end(JSON.stringify(body));

async function collect<T>(items: AsyncIterable<T>): Promise<T[]> {
  const all: T[] = [];
  for await (const item of items) all.push(item);
  return all;
}

test("scrape sends the request, token and headers", async (t) => {
  const { client, calls } = await engine(
    t,
    (_, response) =>
      reply(response, 200, page("https://a.test/", { links: [] })),
    { token: "secret", headers: { "x-team": "docs" } },
  );
  const result = await client.scrape({
    url: "https://a.test/",
    formats: ["markdown", "links"],
  });
  assert.ok(result.ok);
  // These lines also check the types: only the formats asked for are there.
  assert.equal(result.markdown.length, 4);
  assert.deepEqual(result.links, []);
  // @ts-expect-error metadata was not asked for
  void result.metadata;
  assert.equal(calls[0]!.path, "/v1/scrape");
  assert.deepEqual(calls[0]!.body, {
    url: "https://a.test/",
    formats: ["markdown", "links"],
  });
  assert.equal(calls[0]!.headers.authorization, "Bearer secret");
  assert.equal(calls[0]!.headers["x-team"], "docs");
});

test("without formats the defaults are typed as present", async (t) => {
  const { client } = await engine(t, (_, response) =>
    reply(response, 200, page("https://a.test/")),
  );
  const result = await client.scrape({ url: "https://a.test/" });
  assert.ok(result.ok);
  assert.equal(result.markdown, "# Hi");
  assert.equal(result.metadata.noindex, false);
  // @ts-expect-error text was not asked for
  void result.text;
});

test("a page that is still the same has no content", async (t) => {
  const { client, calls } = await engine(t, (_, response) => {
    const { markdown, metadata, ...rest } = page("https://a.test/");
    reply(response, 200, { ...rest, content_hash: "h1", unchanged: true });
  });
  const known: { content_hash?: string } = { content_hash: "h1" };
  const result = await client.scrape({
    url: "https://a.test/",
    if_hash: known.content_hash,
  });
  assert.equal(calls[0]!.body.if_hash, "h1");
  assert.ok(result.ok);
  // These lines also check the types: only a page that has changed has its content.
  if (result.unchanged) {
    // @ts-expect-error there is no content
    assert.equal(result.markdown, undefined);
  } else {
    assert.fail(result.markdown);
  }
});

test("a page in doubt has its content, and nothing to compare", async (t) => {
  const error = { code: "not_found_page", message: "no", retryable: false };
  const { client } = await engine(t, (_, response) =>
    reply(response, 200, { ...page("https://a.test/"), ok: false, error }),
  );
  const result = await client.scrape({ url: "https://a.test/" });
  assert.ok(!result.ok);
  assert.equal(result.markdown, "# Hi");
  // The type knows it too.
  const hash: undefined = result.content_hash;
  assert.equal(hash, undefined);
});

test("a page that could not be read is a result", async (t) => {
  const error = { code: "blocked", message: "no", retryable: false };
  const { client } = await engine(t, (_, response) =>
    reply(response, 200, { ...page("https://a.test/"), ok: false, error }),
  );
  const result = await client.scrape({ url: "https://a.test/" });
  assert.ok(!result.ok);
  assert.equal(result.error.code, "blocked");
});

test("a refused request throws an ApiError and is not repeated", async (t) => {
  const { client, calls } = await engine(t, (_, response) =>
    reply(response, 401, {
      error: { code: "unauthorized", message: "wrong token" },
    }),
  );
  await assert.rejects(client.scrape({ url: "https://a.test/" }), (error) => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.status, 401);
    assert.equal(error.code, "unauthorized");
    assert.equal(error.message, "wrong token");
    return true;
  });
  assert.equal(calls.length, 1);
});

test("a refusal that is not JSON still names the status", async (t) => {
  const { client } = await engine(t, (_, response) =>
    response.writeHead(502).end("<h1>Bad gateway</h1>"),
  );
  await assert.rejects(client.map({ url: "https://a.test/" }), {
    name: "ApiError",
    status: 502,
  });
});

test("a broken answer is a ProtocolError", async (t) => {
  const { client } = await engine(t, (_, response) => response.end("{nope"));
  await assert.rejects(client.map({ url: "https://a.test/" }), ProtocolError);
});

test("429 waits for Retry-After, then tries again", async (t) => {
  const times: number[] = [];
  const { client } = await engine(t, (_, response) => {
    times.push(Date.now());
    if (times.length === 1) reply(response, 429, {}, { "retry-after": "1" });
    else reply(response, 200, page("https://a.test/"));
  });
  assert.ok((await client.scrape({ url: "https://a.test/" })).ok);
  assert.ok(times[1]! - times[0]! >= 950);
});

test("retries are bounded", async (t) => {
  const { client, calls } = await engine(
    t,
    (_, response) => reply(response, 429, {}, { "retry-after": "0" }),
    { maxRetries: 1 },
  );
  await assert.rejects(client.scrape({ url: "https://a.test/" }), ApiError);
  assert.equal(calls.length, 2);
});

test("a long Retry-After is reported, not waited for", async (t) => {
  const { client, calls } = await engine(t, (_, response) =>
    reply(response, 429, {}, { "retry-after": "3600" }),
  );
  await assert.rejects(client.scrape({ url: "https://a.test/" }), {
    retryAfterMs: 3_600_000,
  });
  assert.equal(calls.length, 1);
});

test("a dropped connection is tried again, a dead one is a ConnectionError", async (t) => {
  let tries = 0;
  const { client } = await engine(t, (request, response) => {
    if (++tries === 1) request.socket.destroy();
    else reply(response, 200, page("https://a.test/"));
  });
  assert.ok((await client.scrape({ url: "https://a.test/" })).ok);
  assert.equal(tries, 2);

  const nobody = new ScrapeClient({
    baseUrl: "http://127.0.0.1:1",
    maxRetries: 0,
  });
  await assert.rejects(nobody.scrape({ url: "https://a.test/" }), (error) => {
    assert.ok(error instanceof ConnectionError);
    assert.ok(error.cause);
    return true;
  });
});

test("extract is only repeated when the call says so", async (t) => {
  const { client, calls } = await engine(
    t,
    (_, response) => reply(response, 429, {}, { "retry-after": "0" }),
    { maxRetries: 5 },
  );
  const request = { url: "https://a.test/", schema: { type: "object" } };
  await assert.rejects(client.extract(request), ApiError);
  assert.equal(calls.length, 1);
  await assert.rejects(client.extract(request, { maxRetries: 1 }), ApiError);
  assert.equal(calls.length, 3);
});

test("the client's own time limit is a TimeoutError and is not repeated", async (t) => {
  const { client, calls } = await engine(t, () => {});
  await assert.rejects(
    client.scrape({ url: "https://a.test/" }, { timeout: 50 }),
    TimeoutError,
  );
  assert.equal(calls.length, 1);
});

test("an abort rejects with the caller's reason and closes the request", async (t) => {
  const closed = Promise.withResolvers<void>();
  const { client } = await engine(t, (_, response) => {
    response.on("close", closed.resolve);
  });
  const stop = new AbortController();
  const reason = new Error("changed my mind");
  setTimeout(() => stop.abort(reason), 50);
  await assert.rejects(
    client.scrape({ url: "https://a.test/" }, { signal: stop.signal }),
    reason,
  );
  await closed.promise;
});

test("an abort ends the wait before another try", async (t) => {
  const { client } = await engine(t, (_, response) =>
    reply(response, 429, {}, { "retry-after": "20" }),
  );
  await assert.rejects(
    client.scrape(
      { url: "https://a.test/" },
      { signal: AbortSignal.timeout(80) },
    ),
    { name: "TimeoutError", message: /aborted/ },
  );
});

test("a stream survives any split, also inside a character", async (t) => {
  const items = [
    {
      ...page("https://a.test/é"),
      markdown: "Größe 東京 🕷️\nline two",
      index: 1,
    },
    { ...page("https://a.test/2"), index: 0 },
  ];
  const bytes = Buffer.from(items.map(line).join(""));
  for (const size of [1, 3, 7, bytes.length]) {
    const { client } = await engine(t, async (_, response) => {
      for (let at = 0; at < bytes.length; at += size) {
        response.write(bytes.subarray(at, at + size));
        if (size > 1 || at % 50 === 0) await delay(0);
      }
      response.end();
    });
    const urls = ["https://a.test/2", "https://a.test/é"];
    assert.deepEqual(await collect(client.batch({ urls })), items);
  }
});

test("blank lines are skipped and the last line may lack its end", async (t) => {
  const { client } = await engine(t, (_, response) =>
    response.end(
      `\n\r\n${JSON.stringify({ ...page("https://a.test/"), index: 0 })}`,
    ),
  );
  const items = await collect(client.batch({ urls: ["https://a.test/"] }));
  assert.equal(items.length, 1);
});

test("a malformed line gives what came before it, then a ProtocolError", async (t) => {
  const { client } = await engine(t, (_, response) => {
    response.write(line({ ...page("https://a.test/1"), index: 0 }));
    response.end('{"ok": tru\n');
  });
  const seen: number[] = [];
  await assert.rejects(async () => {
    for await (const item of client.batch({ urls: ["a", "b"] }))
      seen.push(item.index);
  }, ProtocolError);
  assert.deepEqual(seen, [0]);
});

test("a batch that ends early is a ProtocolError", async (t) => {
  const { client } = await engine(t, (_, response) =>
    response.end(line({ ...page("https://a.test/1"), index: 0 })),
  );
  await assert.rejects(
    collect(client.batch({ urls: ["https://a.test/1", "https://a.test/2"] })),
    ProtocolError,
  );
});

test("a connection lost inside a stream is not repeated", async (t) => {
  const { client, calls } = await engine(t, async (_, response) => {
    response.write(line({ ...page("https://a.test/1"), index: 0 }));
    await delay(30);
    response.destroy();
  });
  await assert.rejects(
    collect(client.batch({ urls: ["a", "b"] })),
    ConnectionError,
  );
  assert.equal(calls.length, 1);
});

test("leaving the loop closes the request", async (t) => {
  const closed = Promise.withResolvers<void>();
  const { client } = await engine(t, (_, response) => {
    response.on("close", closed.resolve);
    response.write(line(page("https://a.test/")));
  });
  for await (const item of client.crawl({ url: "https://a.test/" })) {
    assert.ok(item.ok);
    break;
  }
  await closed.promise;
});

test("return() ends a next() that is still waiting", async (t) => {
  const { client } = await engine(t, (_, response) => {
    response.write(line(page("https://a.test/")));
  });
  const pages = client.crawl({ url: "https://a.test/" });
  assert.equal((await pages.next()).done, false);
  const waiting = pages.next();
  await delay(20);
  await pages.return();
  assert.equal((await waiting).done, true);
});

test("a silent stream times out, a slow reader does not", async (t) => {
  const { client } = await engine(t, async (_, response) => {
    response.write(line({ ...page("https://a.test/1"), index: 0 }));
    await delay(20);
    response.write(line({ ...page("https://a.test/2"), index: 1 }));
  });
  const pages = client.batch({ urls: ["a", "b", "c"] }, { timeout: 150 });
  await pages.next();
  await delay(300);
  assert.equal((await pages.next()).done, false);
  await assert.rejects(pages.next(), TimeoutError);
});

test("an abort inside a stream rejects with the caller's reason", async (t) => {
  const { client } = await engine(t, (_, response) => {
    response.write(line(page("https://a.test/")));
  });
  const stop = new AbortController();
  const pages = client.crawl(
    { url: "https://a.test/" },
    { signal: stop.signal },
  );
  await pages.next();
  const reason = new Error("enough");
  setTimeout(() => stop.abort(reason), 20);
  await assert.rejects(pages.next(), reason);
});

test("nothing is sent before the first next()", async (t) => {
  const { client, calls } = await engine(t, (_, response) => response.end());
  client.crawl({ url: "https://a.test/" });
  await delay(30);
  assert.equal(calls.length, 0);
});

test("a base address may have a path, and fetch can be replaced", async () => {
  const urls: string[] = [];
  const client = new ScrapeClient({
    baseUrl: "https://engine.test/scrape/",
    fetch: async (url) => {
      urls.push(url);
      return Response.json({ urls: [] });
    },
  });
  await client.map({ url: "https://a.test/" });
  assert.deepEqual(urls, ["https://engine.test/scrape/v1/map"]);
});

test("a client needs somewhere to send to", () => {
  assert.throws(() => new ScrapeClient({} as ClientOptions), TypeError);
});

test("a crawl gives its pages, then its summary", async (t) => {
  const { client } = await engine(t, (_, response) => {
    response.write(line({ ...page("https://a.test/"), depth: 0 }));
    response.end(line({ summary }));
  });
  const pages = client.crawl({ url: "https://a.test/", formats: ["markdown"] });
  assert.equal(pages.summary, undefined);
  const [first, ...others] = await collect(pages);
  assert.ok(first?.ok);
  assert.equal(first.markdown, "# Hi");
  assert.equal(first.depth, 0);
  assert.equal(others.length, 0);
  assert.deepEqual(pages.summary, summary);
});

test("a crawl without its summary is a ProtocolError", async (t) => {
  const { client } = await engine(t, (_, response) =>
    response.end(line({ ...page("https://a.test/"), depth: 0 })),
  );
  await assert.rejects(
    collect(client.crawl({ url: "https://a.test/" })),
    ProtocolError,
  );
});

test("extract narrows data by valid", async (t) => {
  const { client } = await engine(t, (_, response) =>
    reply(response, 200, {
      ok: true,
      data: { title: "Hi" },
      valid: true,
      problems: [],
      page: page("https://a.test/"),
      usage: { provider: "anthropic", input_tokens: 1, output_tokens: 1 },
      error: null,
    }),
  );
  const answer = await client.extract<{ title: string }>({
    url: "https://a.test/",
    schema: { type: "object" },
  });
  assert.ok(answer.valid);
  assert.equal(answer.data.title, "Hi");
});

test("a transport gets path and body, and returns values or a list", async () => {
  const events: object[] = [];
  const client = new ScrapeClient({
    transport: async ({ path, body }) => {
      events.push({ path, body });
      if (path === "/v1/crawl")
        return [{ ...page("https://a.test/"), depth: 0 }, { summary }];
      return page("https://a.test/");
    },
  });
  assert.ok((await client.scrape({ url: "https://a.test/" })).ok);
  const pages = client.crawl({ url: "https://a.test/" });
  assert.equal((await collect(pages)).length, 1);
  assert.deepEqual(pages.summary, summary);
  assert.deepEqual(events[0], {
    path: "/v1/scrape",
    body: { url: "https://a.test/" },
  });
});

test("a transport's refusal is an ApiError, its own failure a ConnectionError", async () => {
  let calls = 0;
  const refusing = new ScrapeClient({
    transport: async () => ({
      status: 400,
      error: { code: "invalid_request", message: "url is missing" },
    }),
  });
  const wanted = { name: "ApiError", status: 400, code: "invalid_request" };
  await assert.rejects(refusing.scrape({ url: "" }), wanted);
  await assert.rejects(collect(refusing.crawl({ url: "" })), wanted);

  const failing = new ScrapeClient({
    transport: async () => {
      calls++;
      throw new Error("AccessDenied");
    },
  });
  await assert.rejects(
    failing.scrape({ url: "https://a.test/" }),
    ConnectionError,
  );
  assert.equal(calls, 1);
});

test("a transport that ignores its signal still times out", async () => {
  const client = new ScrapeClient({ transport: () => new Promise(() => {}) });
  await assert.rejects(
    client.scrape({ url: "https://a.test/" }, { timeout: 30 }),
    TimeoutError,
  );
});

test("a batch needs every index exactly once", async () => {
  for (const indices of [[0, 0], [0, 2], [0, -1], [0, 0.5], [0, 1, 2]]) {
    const client = new ScrapeClient({
      transport: async () => indices.map((index) => ({ index })),
    });
    await assert.rejects(collect(client.batch({ urls: ["a", "b"] })), ProtocolError);
  }
});

test("a crawl needs one matching terminal summary", async () => {
  const item = { ...page("https://a.test/"), depth: 0 };
  for (const lines of [
    [item, { summary: { ...summary, pages: 2 } }],
    [item, { summary }, item],
    [item, { summary }, { summary }],
  ]) {
    const client = new ScrapeClient({ transport: async () => lines });
    const stream = client.crawl({ url: item.url });
    await assert.rejects(collect(stream), ProtocolError);
    assert.equal(stream.summary, undefined);
  }
});

test("partial chunks do not restart a page timeout", async () => {
  const client = new ScrapeClient({
    baseUrl: "https://a.test",
    fetch: async () => {
      const parts = ['{"index"', ":", "0", "}\n"];
      return new Response(new ReadableStream({
        async pull(controller) {
          await delay(40);
          if (parts.length) controller.enqueue(new TextEncoder().encode(parts.shift()));
          else controller.close();
        },
      }));
    },
  });
  await assert.rejects(
    collect(client.batch({ urls: ["a"] }, { timeout: 110 })),
    TimeoutError,
  );
});
