// Branches: "admin", "editor", "reader" with "guest", and "default". Four outcomes: complexity 4.
// The calls "admin", "reader" and "guest" take 2 of them: tested paths 2.
// "admin" falls through the next two branches. This is no further outcome.
export function rights(role: string): string {
  const list: string[] = [];
  switch (role) {
    case "admin":
      list.push("delete");
    case "editor":
      list.push("write");
    case "reader":
    case "guest":
      list.push("read");
      break;
    default:
      list.push("none");
  }
  return list.join(" ");
}

// No default branch, so the implicit one counts: complexity 3.
export function size(letter: string): number {
  switch (letter) {
    case "s":
      return 1;
    case "m":
      return 2;
  }
  return 0;
}

// The default branch is the first one, and it has a condition: complexity 3.
// The calls 5, 50 and 1 give tested paths 3.
export function price(amount: number): number {
  let value = amount;
  switch (amount) {
    default:
      if (amount > 10) value = 10;
      break;
    case 1:
      value = 0;
  }
  return value;
}
