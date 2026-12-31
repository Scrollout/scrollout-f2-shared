// An arrow function is a module of its own.
export function scale(list, factor = 1) {
  return list.map((n) => n * factor);
}

// kinds/1 has a conditional expression, and kinds/2 has "||": complexity 2 each. kinds has 1.
export function kinds(list) {
  return list
    .map((n) => (n > 0 ? "plus" : "other"))
    .filter((kind) => kind === "plus" || list.length > 2);
}

// adder/1 is inside adder, and adder/1/1 is inside adder/1.
export function adder(first) {
  return (second) => (third = 0) => first + second + third;
}

export function entries(list) {
  return list.map((n) => ({ n }));
}

export function later(n) {
  return function () {
    return n;
  };
}

export function outer(n) {
  function inner(value) {
    return value > 1 ? value : 1;
  }
  return inner(n);
}

// The second function with the name "inner" in this file: inner#2.
export function other(n) {
  function inner(value) {
    return value + 1;
  }
  return inner(n);
}

// Nested calls of the same module. Each call has its own path:
// level 0 gives (false, false), and level 1 gives (true, true). Complexity 3, tested paths 2.
export function nest(level) {
  let text = level > 0 ? nest(level - 1) : "";
  if (level > 0) text += level;
  return text;
}
