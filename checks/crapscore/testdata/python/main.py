"""Call each example with fixed input, and compare each result with the expected one."""
from __future__ import annotations

import asyncio

import decisions
import exits
import forms


# Complexity 2. No result is wrong: 1 path.
def check(name, got, want):
    if got != want:
        raise SystemExit(f"{name}: got {got!r}, want {want!r}")


# Return the name of the fault. Complexity 2. Each call gives a fault: 1 path.
def fault(function, *values):
    try:
        function(*values)
    except Exception as error:
        return type(error).__name__
    return "none"


def check_conditions():
    check("nist", decisions.nist(True, True, 5), 5)
    check("nist", decisions.nist(False, False, 5), 5)
    check("grade", decisions.grade(-1), "minus")
    check("grade", decisions.grade(0), "zero")
    check("grade", decisions.grade(1), "plus")
    check("sign", decisions.sign(-1), "minus")
    check("both", decisions.both(True, True), "both")
    check("both", decisions.both(True, False), "not both")
    check("first_true", decisions.first_true("a", 0, 0), "a")
    check("first_true", decisions.first_true(0, "b", 0), "b")
    check("first_true", decisions.first_true(0, None, ""), "")
    check("neither", decisions.neither(True, False), "one")
    check("neither", decisions.neither(False, True), "one")
    check("neither", decisions.neither(False, False), "neither")
    check("between", decisions.between(1, 2, 3), True)
    check("between", decisions.between(3, 2, 5), False)
    check("rising", decisions.rising(1, 2, 3, 4), True)
    check("rising", decisions.rising(2, 1, 3, 4), False)
    check("rising", decisions.rising(1, 3, 2, 4), False)
    check("rising", decisions.rising(1, 2, 4, 3), False)
    check("ordered", decisions.ordered(iter([1, 2, 3])), True)
    check("label", decisions.label("a"), "<a>")
    check("label", decisions.label(""), "<none>")


def check_loops():
    check("halve", decisions.halve(1), 100)
    check("halve", decisions.halve(4), 102)
    check("constant", decisions.constant(1), 1)
    check("constant", decisions.constant(3), 3)
    check("drain", decisions.drain([1, 2]), 3)
    check("search", decisions.search([], 1), "missing")
    check("search", decisions.search([1], 1), "found")
    check("search", decisions.search([2], 1), "missing")
    check("search", decisions.search([None], 1), "missing")
    check("positives", decisions.positives([]), [])
    check("positives", decisions.positives([1]), [1])
    check("positives", decisions.positives([-1]), [])
    check("pairs", decisions.pairs([], []), set())
    check("pairs", decisions.pairs([1], []), set())
    check("pairs", decisions.pairs([1], [2]), {(1, 2)})
    check("parity", decisions.parity([1, 2]), {1: "odd", 2: "even"})
    check("inside", decisions.inside([5]), [5])
    check("inside", decisions.inside([-1]), [])
    check("inside", decisions.inside([10]), [])
    check("inside", decisions.inside([]), [])
    check("squares", decisions.squares([]), 0)
    check("squares", decisions.squares([2, 0]), 4)
    check("has_even", decisions.has_even([1, 2, 3]), True)


def check_branches():
    check("day", decisions.day(1), "Monday")
    check("day", decisions.day(6), "weekend")
    check("day", decisions.day(7), "weekend")
    check("form", decisions.form([1]), "one")
    check("form", decisions.form([-1]), "other")
    check("form", decisions.form([1, 2]), "two")
    check("form", decisions.form("a"), "other")
    check("month", decisions.month(1), "January")
    check("month", decisions.month(2), "February")
    check("month", decisions.month(3), "March")
    check("month", decisions.month(10), "late")


def check_exits():
    values = []
    exits.add(values, None)
    exits.add(values, 1)
    check("add", values, [1])
    check("positive", exits.positive(3), 3)
    check("positive", fault(exits.positive, 0), "ValueError")
    check("pass_on", exits.pass_on(-1), 0)
    check("pass_on", fault(exits.pass_on, 0), "ValueError")
    check("checked", exits.checked(1), 1)
    check("checked", fault(exits.checked, 0), "AssertionError")
    check("quiet", exits.quiet(1), 1)
    check("quiet", exits.quiet(0), 0)
    check("depth", exits.depth(2), 2)


def check_handlers():
    log = []
    check("handled", exits.handled(5), 6)
    check("handled", exits.handled(-5), -1)
    check("unmatched", fault(exits.unmatched), "KeyError")
    check("cleaned", exits.cleaned(log, 1), 1)
    check("cleaned", fault(exits.cleaned, log, -1), "ValueError")
    check("translated", exits.translated("7"), 7)
    check("translated", fault(exits.translated, "x"), "KeyError")
    check("raised_again", fault(exits.raised_again, "x"), "ValueError")
    check("classified", exits.classified(log, dict), "fine {}")
    check("classified", exits.classified(log, {}.popitem), "key")
    check("classified", exits.classified(log, chr), "value")
    check("anything", exits.anything(chr), None)
    check("added", exits.added([]), 0)
    check("added", exits.added(["1"]), 1)
    check("added", exits.added(["x"]), -1)
    check("added", exits.added(["1", "2", "x"]), -1)
    check("checked_inside", exits.checked_inside(1), 1)
    check("checked_inside", exits.checked_inside(0), 0)
    check("finishing", exits.finishing(log, 0), 0)
    check("finishing", exits.finishing(log, 1), 1)
    check("log", log, ["done", "done", "end", "end", "end", "none", "some"])


def check_generators():
    check("countdown", list(exits.countdown(0)), [])
    check("countdown", list(exits.countdown(2)), [2, 1])
    check("framed", list(exits.framed(1)), ["start", 1, "end"])
    check("first_number", exits.first_number(), 1)
    check("together", asyncio.run(exits.together()), (["first", "second"], True))


def check_forms():
    check("size", forms.size(11), "large")
    check("double", forms.double(4), 8)
    check("double", forms.double.__doc__, "Return n two times.")
    check("greet", forms.greet(), ("tag", "hello you"))
    check("calls", forms.CALLS, ["double", "greet"])
    check("nothing", forms.nothing(), None)
    check("nothing", forms.nothing.__doc__, "Do nothing.")
    check("short", forms.short(0), 1)
    check("short", forms.short(5), 5)
    shape = forms.Shape.unit()
    shape.size = 3
    check("Shape.size", shape.size, 3)
    shape.size = -1
    check("Shape.size", shape.size, 3)
    check("Shape.sides", forms.Shape.sides, 4)
    check("Square", forms.Square(3).area, 9)
    check("counter", forms.counter(), 2)
    check("mixed", forms.mixed([1, 2, 3]), 5)
    check("curried", forms.curried()(5)(3), 2)


# This function never reaches its end, because exits.stop ends the program: complexity 1, 0 paths.
def main():
    check_conditions()
    check_loops()
    check_branches()
    check_exits()
    check_handlers()
    check_generators()
    check_forms()
    exits.stop(0)


# The code outside each function does not reach its end either: complexity 2, 0 paths. Score 2^3 / 2 + 2 = 6.
if __name__ == "__main__":
    main()
