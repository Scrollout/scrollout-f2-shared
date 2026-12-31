export function halves(n: number): number {
  let count = 0;
  let rest = n;
  while (rest > 1) {
    rest = Math.floor(rest / 2);
    count += 1;
  }
  return count;
}

// One call: tested paths 1 of 2.
export function digits(n: number): number {
  let count = 0;
  let rest = n;
  do {
    rest = Math.floor(rest / 10);
    count += 1;
  } while (rest > 0);
  return count;
}

// A constant condition is a decision too: complexity 3.
// The false outcome never occurs. Each row is (1, loop true, loop false, if true, if false).
// The rows are (1, 1, 0, 1, 0), (1, 3, 0, 1, 2) and (1, 4, 0, 1, 3). Only 2 of them are independent.
export function nextPower(limit: number): number {
  let power = 1;
  while (true) {
    if (power > limit) return power;
    power *= 2;
  }
}

// A loop without a condition adds 0: complexity 2.
export function ticks(limit: number): number {
  let count = 0;
  for (;;) {
    count += 1;
    if (count >= limit) break;
  }
  return count;
}

// The third part alone is not a condition: complexity 2.
export function firstMultiple(start: number, factor: number): number {
  for (let n = start; ; n += 1) {
    if (n % factor === 0) return n;
  }
}

export function sumTo(n: number): number {
  let sum = 0;
  for (let i = 1; i <= n; i += 1) sum += i;
  return sum;
}

export function names(object: Record<string, number>): string {
  const found: string[] = [];
  for (const name in object) found.push(name);
  return found.join(",");
}

// Loop and "if": complexity 3. Each row is (1, next, end, if true, if false).
// The rows are (1, 2, 1, 0, 2), (1, 2, 0, 1, 1) and (1, 0, 1, 0, 0): tested paths 3.
export function sumUntil(list: readonly number[], limit: number): number {
  let sum = 0;
  for (const n of list) {
    if (n > limit) break;
    sum += n;
  }
  return sum;
}

// "continue" adds 0: complexity 3. One call with both outcomes is one path.
export function odd(list: readonly number[]): string {
  const found: number[] = [];
  for (const n of list) {
    if (n % 2 === 0) continue;
    found.push(n);
  }
  return found.join(",");
}
