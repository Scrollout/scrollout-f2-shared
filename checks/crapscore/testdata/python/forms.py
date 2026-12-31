"""Constructs that are hard to change without an effect.

The code outside each function has complexity 5: a conditional expression, the "if" in the body of the class,
"and" in a default value, and "or" in the argument of a decorator. It runs once: 1 path. Score 4^3 / 5 + 5.
"""
from __future__ import annotations

import functools

LIMIT = 10 if __name__ else 5
CALLS = []

# A function without a name outside each function: <main>/1. Complexity 2, 1 path.
size = lambda n: "large" if n > LIMIT else "small"


# A decorator. The function inside has a name, so its name has no number. Both have complexity 1.
def logged(function):
    @functools.wraps(function)
    def wrapper(*values):
        CALLS.append(function.__name__)
        return function(*values)

    return wrapper


# A decorator with an argument. The second function "wrapper" of this file is wrapper#2.
def tagged(tag):
    def decorate(function):
        def wrapper(*values):
            return tag, function(*values)

        return wrapper

    return decorate


# The place of a function with a decorator is the line of "def".
@logged
def double(n):
    """Return n two times."""
    return n * 2


@tagged(None or "tag")
@logged
def greet(name=LIMIT and "you"):
    """The text of a function stays its first statement."""
    return "hello " + name


# A function with only a text ends at the end of its body.
def nothing():
    """Do nothing."""


def short(n): return n or 1


class Shape:
    """The code in the body of a class belongs to the surrounding module."""

    if LIMIT > 5:
        sides = 4
    else:
        sides = 3

    def __init__(self, length):
        self.length = length

    @property
    def size(self):
        return self.length

    # The second method with the same name is Shape.size#2.
    @size.setter
    def size(self, length):
        if length > 0: self.length = length

    @staticmethod
    def unit():
        return Shape(1)


class Square(Shape):
    def __init__(self, length):
        super().__init__(length)
        self.area = length * length


# The function inside changes a variable of the outer one.
def counter():
    count = 0

    def step():
        nonlocal count
        count += 1
        return count

    step()
    return step()


# A function without a name and a generator expression share one count: mixed/1 and mixed/2.
# The generator expression has complexity 3. Its values are 1, 2, and 3. One call gives 1 path.
def mixed(values):
    keep = lambda value: value > 1
    return sum(value for value in values if keep(value))


# A function without a name in another one: curried/1 and curried/1/1, on the same line.
def curried():
    return lambda a: lambda b: a - b
