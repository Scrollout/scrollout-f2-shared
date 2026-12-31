import type { Optional, Reader, SizeOf } from "./types.ts";

// A signature without a body is no module. The module is the third line, and its name has no number.
// Complexity 3: "if" and "??". Tested paths 2.
export function pick(value: string): string;
export function pick(value: number, other?: number): number;
export function pick(value: string | number, other?: number): string | number {
  if (typeof value === "string") return value.trim();
  return value + (other ?? 0);
}

export function isText(value: unknown): value is string {
  return typeof value === "string";
}

// A default type, "extends" and a conditional type: complexity 1.
export function read<T extends object = { size?: number }>(value: T, key: keyof T): T extends { size?: number } ? SizeOf<T> : never {
  return value[key] as T extends { size?: number } ? SizeOf<T> : never;
}

// Only the last parameter has a default value: complexity 2. Tested paths 1.
export function run(task: Reader<number>, options?: Optional<{ step: number }>, step: number = 2): number {
  return task(step)!;
}

export function last(list: readonly number[]): number {
  const index = (list.length - 1) satisfies number;
  return list[index]!;
}

export function checked(value: unknown): asserts value is string {
  if (typeof value !== "string") throw new TypeError("no text");
}
