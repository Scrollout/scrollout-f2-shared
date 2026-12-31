export function greet(name: string, greeting: string = "Hello"): string {
  return `${greeting} ${name}`;
}

// The parameter and the value inside it have a default value: complexity 3.
export function area({ width = 1, height }: { width?: number; height: number } = { height: 2 }): number {
  return width * height;
}

// Two default values in an array: complexity 3. Tested paths 2.
export function addPair(list: number[]): number {
  const [first = 0, second = 0] = list;
  return first + second;
}

// Loop and default value: complexity 3. Tested paths 2.
export function addSizes(items: { size?: number }[]): number {
  let sum = 0;
  for (const { size = 1 } of items) sum += size;
  return sum;
}

// A default value in an assignment without a declaration: complexity 2.
export function highest(limits: { high?: number }): number {
  let high: number;
  ({ high = 9 } = limits);
  return high;
}
