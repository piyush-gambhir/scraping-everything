import { ProtocolError } from "./errors.ts";

/** Reads one JSON value per line. Lines and characters may be split across chunks anywhere. */
export async function* parseLines(
  chunks: AsyncIterable<Uint8Array>,
): AsyncGenerator<unknown, void, void> {
  const decoder = new TextDecoder("utf-8", { fatal: true });
  // Pieces of a line that has not ended yet. Joined once, so a long line stays cheap.
  let pending: string[] = [];

  const decode = (chunk?: Uint8Array): string => {
    try {
      return chunk ? decoder.decode(chunk, { stream: true }) : decoder.decode();
    } catch (cause) {
      throw new ProtocolError("The stream is not valid UTF-8.", { cause });
    }
  };

  for await (const chunk of chunks) {
    const lines = decode(chunk).split("\n");
    const rest = lines.pop()!;
    for (const line of lines) {
      const whole = pending.length ? pending.join("") + line : line;
      pending = [];
      if (whole.trim()) yield parseLine(whole);
    }
    if (rest) pending.push(rest);
  }

  const last = pending.join("") + decode();
  if (last.trim()) yield parseLine(last);
}

function parseLine(line: string): unknown {
  try {
    return JSON.parse(line);
  } catch (cause) {
    throw new ProtocolError(
      `The stream has a line that is not JSON (${line.length} characters).`,
      { cause },
    );
  }
}
