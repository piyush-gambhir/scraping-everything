/**
 * Every error this client throws, apart from an abort you asked for: that rejects with your
 * signal's own reason. A page that could not be read is a result with `ok: false`, not an error.
 */
export class ScrapeClientError extends Error {
  override name = "ScrapeClientError";
}

/** The engine answered, and refused the request: a bad field, a wrong token, or too much work. */
export class ApiError extends ScrapeClientError {
  override name = "ApiError";
  readonly status: number;
  /** The engine's own code, if it sent one. */
  readonly code: string | undefined;
  /** How long the engine asked to be left alone, in milliseconds. */
  readonly retryAfterMs: number | undefined;

  constructor(
    message: string,
    details: { status: number; code?: string; retryAfterMs?: number },
  ) {
    super(message);
    this.status = details.status;
    this.code = details.code;
    this.retryAfterMs = details.retryAfterMs;
  }
}

/** The engine could not be reached, or the connection broke. The reason is in `cause`. */
export class ConnectionError extends ScrapeClientError {
  override name = "ConnectionError";
}

/** The engine took longer than the client's own `timeout`. */
export class TimeoutError extends ScrapeClientError {
  override name = "TimeoutError";
}

/** The answer was not what the engine sends: broken JSON, or a stream that ended early. */
export class ProtocolError extends ScrapeClientError {
  override name = "ProtocolError";
}
