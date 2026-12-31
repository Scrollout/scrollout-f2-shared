// Calls the example modules with fixed input, in a fixed order.
import { adds, numbers, reads, refuses, relay, waits } from "./async.js";
import { price, rights, size } from "./branches.js";
import { Counter, LoudCounter } from "./classes.js";
import { allowed, func, opposite, sign, title, withOneCall } from "./conditions.js";
import * as faults from "./faults.js";
import { adder, entries, kinds, later, nest, other, outer, scale } from "./functions.js";
import { firstLetter, steps, upTo } from "./generators.js";
import { findRow, shorten } from "./labels.js";
import * as loops from "./loops.js";
import * as operators from "./operators.js";
import { addPair, addSizes, area, greet, highest } from "./parameters.js";
import { option } from "./settings.js";

// The "throw" never runs, so there is only one path.
function check(name, actual, expected) {
  if (actual !== expected) throw new Error(`${name}: got ${actual}, want ${expected}`);
}

// Gives back the text of the fault.
function fault(run, ...values) {
  try {
    run(...values);
    return "no fault";
  } catch (error) {
    return error.message;
  }
}

async function rejection(promise) {
  try {
    await promise;
    return "no fault";
  } catch (error) {
    return error.message;
  }
}

function withPrefix(text) {
  return `${this.prefix} ${text}`;
}

// The program stops inside this call, so this call and <main> are no paths.
function stop() {
  process.exit(0);
}

// A function without a name, also with a variable for it: <main>/1.
const triple = (n) => n * 3;

check("func", func(5, true, true), 5);
check("func", func(5, false, false), 5);
check("sign", sign(3), "plus");
check("sign", sign(-3), "minus");
check("sign", sign(0), "zero");
check("allowed", allowed(true, false, false), true);
check("allowed", allowed(false, true, false), true);
check("allowed", allowed(false, false, false), false);
check("title", title("ann", true), "ann s");
check("title", title("", false), "nobody");
check("opposite", opposite(true), false);
check("withOneCall", withOneCall(9), "f");
check("withOneCall", withOneCall(8), "f");

check("halves", loops.halves(1), 0);
check("halves", loops.halves(4), 2);
check("digits", loops.digits(123), 3);
check("nextPower", loops.nextPower(0), 1);
check("nextPower", loops.nextPower(3), 4);
check("nextPower", loops.nextPower(5), 8);
check("ticks", loops.ticks(1), 1);
check("ticks", loops.ticks(3), 3);
check("firstMultiple", loops.firstMultiple(5, 4), 8);
check("sumTo", loops.sumTo(3), 6);
check("names", loops.names({ a: 1, b: 2 }), "a,b");
check("names", loops.names({}), "");
check("sumUntil", loops.sumUntil([1, 2], 10), 3);
check("sumUntil", loops.sumUntil([1, 9], 5), 1);
check("sumUntil", loops.sumUntil([], 5), 0);
check("odd", loops.odd([1, 2]), "1");

check("findRow", findRow([], 5), -1);
check("findRow", findRow([[]], 5), -1);
check("findRow", findRow([[0, 5]], 5), -1);
check("findRow", findRow([[1], [5]], 5), 1);
check("shorten", shorten("ab"), "ab");
check("shorten", shorten("abcd"), "abc");

check("rights", rights("admin"), "delete write read");
check("rights", rights("reader"), "read");
check("rights", rights("guest"), "read");
check("size", size("s"), 1);
check("size", size("x"), 0);
check("price", price(5), 5);
check("price", price(50), 10);
check("price", price(1), 0);

check("port", operators.port({ port: 0 }), 0);
check("port", operators.port({}), 25);
check("fill", operators.fill({}), "none 1 undefined");
check("fill", operators.fill({ name: "a", count: 2, open: true }), "a 2 yes");
check("city", operators.city(undefined), undefined);
check("city", operators.city({}), undefined);
check("city", operators.city({ address: { city: "Cluj" } }), "Cluj");
check("street", operators.street(null), undefined);
check("street", operators.street({ address: { street: "Main" } }), "Main");
check("firstOf", operators.firstOf([7]), 7);
check("notify", operators.notify({}, "ann"), undefined);
check("notify", operators.notify({ prefix: "to", send: withPrefix }, "ann"), "to ann");
check("notifyFirst", operators.notifyFirst(undefined, 1), "nobody");
check("notifyFirst", operators.notifyFirst({ list: [] }, 1), "nobody");
check("notifyFirst", operators.notifyFirst({ list: [triple] }, 2), 6);

check("greet", greet("ann"), "Hello ann");
check("greet", greet("ann", "Bye"), "Bye ann");
check("area", area(), 2);
check("area", area({ height: 3 }), 3);
check("area", area({ width: 2, height: 3 }), 6);
check("addPair", addPair([]), 0);
check("addPair", addPair([1, 2]), 3);
check("addSizes", addSizes([]), 0);
check("addSizes", addSizes([{ size: 2 }, {}]), 3);
check("highest", highest({}), 9);

const log = [];
check("parse", faults.parse("7"), 7);
check("parse", fault(faults.parse, "bad"), "bad text");
check("fails", fault(faults.fails, "x"), "failed: x");
check("isBig", faults.isBig("5"), false);
check("isBig", fault(faults.isBig, "bad"), "bad text");
check("parseOrZero", faults.parseOrZero(""), 0);
check("parseOrZero", fault(faults.parseOrZero, "bad"), "bad text");
check("handled", faults.handled(true), "strict");
check("handled", faults.handled(false), "free");
check("interrupted", faults.interrupted(1), "handled");
check("interrupted", faults.interrupted(-1), "handled");
check("notInterrupted", faults.notInterrupted(1), "failed: plus");
check("notInterrupted", faults.notInterrupted(-1), "failed: minus");
check("sumValid", faults.sumValid(["1"]), 1);
check("sumValid", faults.sumValid(["1", "bad"]), 0);
check("sumValid", faults.sumValid([]), 0);
check("closes", faults.closes(log, false), "fine");
check("closes", fault(faults.closes, log, true), "broken");
check("outerHandler", faults.outerHandler(log, false), "fine");
check("outerHandler", faults.outerHandler(log, true), "inner handled");
check("translates", faults.translates("7"), 7);
check("translates", fault(faults.translates, "bad"), "translated: bad text");
check("parseAndLog", faults.parseAndLog(log, "7"), 7);
check("parseAndLog", faults.parseAndLog(log, "bad"), -1);
check("guarded", faults.guarded([1]), "fine");
check("guarded", faults.guarded([1, -1]), "negative");
check("marks", faults.marks(log, ["a", ""]), 2);
check("log", log.join(" "), "closed closed closed closed 7 bad x-");
check("fault", fault(opposite, true), "no fault");

const gate = Promise.withResolvers();
const early = relay(true, gate.promise);
const late = relay(false, gate.promise);
gate.resolve();
check("relay", await early, "early end");
check("relay", await late, "late");
waits(true, new Promise(() => {}));
check("waits", await waits(false), "done");
check("reads", await reads(Promise.resolve("")), "empty");
check("reads", await rejection(reads(Promise.reject(new Error("closed")))), "closed");
check("refuses", await refuses(0), "accepted");
check("refuses", await rejection(refuses(5)), "code 5");
check("adds", await adds(numbers(3)), 6);
check("adds", await adds(numbers(0)), 0);
check("rejection", await rejection(Promise.resolve()), "no fault");

check("upTo", [...upTo(2)].join(","), "1,2");
check("upTo", [...upTo(0)].join(","), "");
check("firstLetter", firstLetter("ab"), "a");
const long = steps(true);
const short = steps(false);
check("steps", long.next().value, "long");
check("steps", short.next().value, "short");
check("steps", long.next().value, "more");
check("steps", short.next().done, true);
check("steps", long.next().done, true);

check("scale", scale([1, 2]).join(","), "1,2");
check("scale", scale([1, 2], 3).join(","), "3,6");
check("kinds", kinds([1, -1]).join(","), "plus");
check("adder", adder(1)(2)(3), 6);
check("adder", adder(1)(2)(), 3);
check("entries", JSON.stringify(entries([4])), '[{"n":4}]');
check("later", later(8)(), 8);
check("outer", outer(5), 5);
check("other", other(5), 6);
check("nest", nest(1), "1");

const counter = Counter.from([2, 3]);
check("Counter.value", counter.value, 5);
check("Counter.value", fault(Reflect.set, counter, "value", -1), "negative");
check("Counter.add", counter.add().value, 6);
check("Counter.later", await counter.later(null), 6);
counter.value = 2;
check("Counter.countdown", [...counter.countdown()].join(","), "2,1");
check("LoudCounter.add", new LoudCounter("loud").add(), "loud: 2");

check("option", option("port"), 25);
check("triple", triple(2), 6);
stop();
