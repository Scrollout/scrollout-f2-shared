// "throw" outside each "try" block is an exit: tested paths 2.
export function parse(text: string): number {
  if (text === "bad") throw new Error("bad text");
  return Number(text);
}

export function fails(text: string): never {
  throw new Error(`failed: ${text}`);
}

// The fault of parse passes through this module, so the call "bad" is no path. Tested paths 1.
export function isBig(text: string): boolean {
  const value = parse(text);
  if (value > 10) return true;
  return false;
}

// The fault comes from the value of the return statement, so this call is no path. Tested paths 1.
export function parseOrZero(text: string): number {
  if (text === "") return 0;
  return parse(text);
}

// "throw" inside a "try" block with a handler is no exit. The call ends after the handler.
// Complexity 3: "if" and "catch". Tested paths 2.
export function handled(strict: boolean): string {
  let result = "free";
  try {
    if (strict) throw new Error("strict");
  } catch (error) {
    result = (error as Error).message;
  }
  return result;
}

// If the handler runs, the decision inside the "try" block does not count.
// So both calls give the same row: complexity 3, tested paths 1.
export function interrupted(n: number): string {
  try {
    return fails(n > 0 ? "plus" : "minus");
  } catch {
    return "handled";
  }
}

// A decision before the "try" block counts, also if the handler runs.
// So both calls give different rows: complexity 3, tested paths 2.
export function notInterrupted(n: number): string {
  const kind = n > 0 ? "plus" : "minus";
  try {
    return fails(kind);
  } catch (error) {
    return (error as Error).message;
  }
}

// Each iteration starts the "try" block again. Only the interrupted one loses its decisions.
// Complexity 4: loop, conditional expression and "catch".
// Each row is (1, next, end, plus, not plus, handler, no handler).
// ["1"]        gives (1, 1, 1, 1, 0, 0, 1)
// ["1", "bad"] gives (1, 2, 1, 1, 0, 1, 1)
// []           gives (1, 0, 1, 0, 0, 0, 0)
// Tested paths 3.
export function sumValid(texts: string[]): number {
  let sum = 0;
  for (const text of texts) {
    try {
      const factor = text !== "0" ? 1 : 2;
      sum += factor * parse(text);
    } catch {
      sum -= 1;
    }
  }
  return sum;
}

// A "try" block without a handler: "throw" is an exit. "finally" adds 0: complexity 2, tested paths 2.
export function closes(log: string[], broken: boolean): string {
  try {
    if (broken) throw new Error("broken");
    return "fine";
  } finally {
    log.push("closed");
  }
}

// The inner "try" block has no handler, but the outer one has: "throw" is no exit.
// Complexity 3, tested paths 2.
export function outerHandler(log: string[], broken: boolean): string {
  try {
    try {
      if (broken) throw new Error("inner");
    } finally {
      log.push("closed");
    }
    return "fine";
  } catch (error) {
    return `${(error as Error).message} handled`;
  }
}

// "throw" inside a handler is an exit, because no other "try" block is around it: tested paths 2.
export function translates(text: string): number {
  try {
    return parse(text);
  } catch (error) {
    throw new Error(`translated: ${(error as Error).message}`);
  }
}

// Handler and "finally" together: complexity 2.
export function parseAndLog(log: string[], text: string): number {
  try {
    return parse(text);
  } catch {
    return -1;
  } finally {
    log.push(text);
  }
}

// The arrow function is a module of its own, and it has no "try" block. So its "throw" is an exit.
// guarded: complexity 2, tested paths 2. guarded/1: complexity 2, tested paths 2.
export function guarded(list: number[]): string {
  try {
    list.forEach((n) => {
      if (n < 0) throw new Error("negative");
    });
    return "fine";
  } catch (error) {
    return (error as Error).message;
  }
}

// A function inside "finally" can have a decision. It belongs to marks/1.
export function marks(log: string[], names: string[]): number {
  try {
    return names.length;
  } finally {
    log.push(names.map((name) => (name ? "x" : "-")).join(""));
  }
}
