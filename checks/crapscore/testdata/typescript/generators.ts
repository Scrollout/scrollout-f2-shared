export function* upTo(limit: number): Generator<number> {
  for (let n = 1; n <= limit; n += 1) yield n;
}

// The only call ends before the last value, so it is no path. Tested paths 0.
export function* letters(text: string): Generator<string> {
  for (const letter of text) yield letter;
}

// This module ends the generator early. Its own path is complete.
export function firstLetter(text: string): string {
  for (const letter of letters(text)) return letter;
  return "none";
}

// The next call starts before the earlier one ends. Each one has its own path.
// Complexity 3, tested paths 2.
export function* steps(long: boolean): Generator<string> {
  yield long ? "long" : "short";
  if (long) yield "more";
}
