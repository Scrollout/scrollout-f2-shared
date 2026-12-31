// Two calls run at the same time. Each one has its own path: (true, true) and (false, false).
// Complexity 3, tested paths 2.
export async function relay(early: boolean, gate: Promise<void>): Promise<string> {
  let path = early ? "early" : "late";
  await gate;
  if (early) path += " end";
  return path;
}

// The call with true never ends, so it is no path. Tested paths 1.
export async function waits(long: boolean, forever?: Promise<void>): Promise<string> {
  if (long) await forever;
  return "done";
}

// The fault of the promise passes through the module, so this call is no path. Tested paths 1.
export async function reads(source: Promise<string>): Promise<string> {
  const text = await source;
  if (text === "") return "empty";
  return text;
}

// An asynchronous "throw" is an exit too.
export async function refuses(code: number): Promise<string> {
  await null;
  if (code > 0) throw new Error(`code ${code}`);
  return "accepted";
}

export async function* numbers(limit: number): AsyncGenerator<number> {
  for (let n = 1; n <= limit; n += 1) {
    await null;
    yield n;
  }
}

export async function adds(source: AsyncIterable<number>): Promise<number> {
  let sum = 0;
  for await (const n of source) sum += n;
  return sum;
}
