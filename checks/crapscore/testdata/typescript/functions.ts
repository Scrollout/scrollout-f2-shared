// An arrow function is a module of its own.
export function scale(list: number[], factor = 1): number[] {
  return list.map((n) => n * factor);
}

// kinds/1 has a conditional expression, and kinds/2 has "||": complexity 2 each. kinds has 1.
export function kinds(list: number[]): string[] {
  return list
    .map((n) => (n > 0 ? "plus" : "other"))
    .filter((kind) => kind === "plus" || list.length > 2);
}

// adder/1 is inside adder, and adder/1/1 is inside adder/1.
export function adder(first: number): (second: number) => (third?: number) => number {
  return (second: number) => (third: number = 0): number => first + second + third;
}

export function entries(list: number[]): { n?: number }[] {
  return list.map((n) => ({ n }));
}

export function later(n: number): () => number {
  return function (): number {
    return n;
  };
}

export function outer(n: number): number {
  function inner(value: number): number {
    return value > 1 ? value : 1;
  }
  return inner(n);
}

// The second function with the name "inner" in this file: inner#2.
export function other(n: number): number {
  function inner(value: number): number {
    return value + 1;
  }
  return inner(n);
}

// Nested calls of the same module. Each call has its own path:
// level 0 gives (false, false), and level 1 gives (true, true). Complexity 3, tested paths 2.
export function nest(level: number): string {
  let text = level > 0 ? nest(level - 1) : "";
  if (level > 0) text += level;
  return text;
}
