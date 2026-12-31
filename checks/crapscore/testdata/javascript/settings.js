// The code outside each function is the module <main>: loop and conditional expression, complexity 3.
// It runs only once: tested paths 1.
const options = new Map();
for (const name of ["port", "size"]) {
  options.set(name, name === "port" ? 25 : 10);
}

export function option(name) {
  return options.get(name);
}
