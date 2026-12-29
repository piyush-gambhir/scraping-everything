/**
 * Results in the order they arrive. The request starts with the first `next()`, and leaving a
 * `for await` loop ends it. A stream can be read once.
 */
export class ResultStream<T, S = undefined> implements AsyncIterableIterator<
  T,
  void,
  void
> {
  readonly #closed = new AbortController();
  readonly #results: AsyncGenerator<T, void, void>;
  #summary: S | undefined;

  /** @internal */
  constructor(
    open: (closed: AbortSignal) => AsyncIterable<unknown>,
    /** Sorts each line into a result or the totals, and checks that the stream is complete. */
    sort: LineSorter<T, S>,
  ) {
    this.#results = this.#read(open, sort);
  }

  /** The totals, once the last result has been read. */
  get summary(): S | undefined {
    return this.#summary;
  }

  next(): Promise<IteratorResult<T, void>> {
    return this.#results.next();
  }

  /** Stops the request. A `next()` that is still waiting ends too. */
  return(): Promise<IteratorResult<T, void>> {
    this.#closed.abort();
    return this.#results.return();
  }

  [Symbol.asyncIterator](): this {
    return this;
  }

  async *#read(
    open: (closed: AbortSignal) => AsyncIterable<unknown>,
    sort: LineSorter<T, S>,
  ): AsyncGenerator<T, void, void> {
    let summary: S | undefined;
    try {
      for await (const line of open(this.#closed.signal)) {
        const sorted = sort.line(line);
        if ("summary" in sorted) summary = sorted.summary;
        else yield sorted.result;
      }
      sort.end();
      this.#summary = summary;
    } catch (error) {
      if (!this.#closed.signal.aborted) throw error;
    }
  }
}

export interface LineSorter<T, S> {
  line(line: unknown): { result: T } | { summary: S };
  /** Throws if something is missing. */
  end(): void;
}
