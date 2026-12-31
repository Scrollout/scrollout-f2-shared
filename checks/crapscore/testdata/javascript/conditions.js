// This file has only declarations, so it has no module <main>.

// The example of NIST SP 500-235, section 5.2: two decisions in sequence, complexity 3.
// The calls true, true and false, false execute each statement and each branch, but only 2 paths.
export function func(a, condition1, condition2) {
  let value = a;
  if (condition1) value += 1;
  if (condition2) value -= 1;
  return value;
}

// "if" and "else if": complexity 3. Three calls take the three ways.
export function sign(n) {
  if (n > 0) {
    return "plus";
  } else if (n < 0) {
    return "minus";
  }
  return "zero";
}

// "if", "||" and "&&": complexity 4. "!" adds 0.
// Tested paths 3: (true, -, false), (false, true, false), (false, false, -).
export function allowed(user, admin, blocked) {
  if ((user || admin) && !blocked) {
    return true;
  }
  return false;
}

// Operators that give a value, and a conditional expression: complexity 4. Tested paths 2.
export function title(name, short) {
  const text = name || "nobody";
  const mark = short && "s";
  return mark ? `${text} ${mark}` : text;
}

export function opposite(flag) {
  return !flag;
}

// Complexity 6 and no call: the score is 42, above the limit.
export function withoutCall(n) {
  if (n > 5) return "f";
  if (n > 4) return "e";
  if (n > 3) return "d";
  if (n > 2) return "c";
  return n > 1 ? "b" : "a";
}

// Complexity 6 and one tested path: the score is 26.83, within the limit.
// Two equal calls are one path.
export function withOneCall(n) {
  if (n > 5) return "f";
  if (n > 4) return "e";
  if (n > 3) return "d";
  if (n > 2) return "c";
  return n > 1 ? "b" : "a";
}
