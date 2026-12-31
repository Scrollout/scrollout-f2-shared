export function greet(name, greeting = "Hello") {
  return `${greeting} ${name}`;
}

// The parameter and the value inside it have a default value: complexity 3.
export function area({ width = 1, height } = { height: 2 }) {
  return width * height;
}

// Two default values in an array: complexity 3. Tested paths 2.
export function addPair(list) {
  const [first = 0, second = 0] = list;
  return first + second;
}

// Loop and default value: complexity 3. Tested paths 2.
export function addSizes(items) {
  let sum = 0;
  for (const { size = 1 } of items) sum += size;
  return sum;
}

// A default value in an assignment without a declaration: complexity 2.
export function highest(limits) {
  let high;
  ({ high = 9 } = limits);
  return high;
}
