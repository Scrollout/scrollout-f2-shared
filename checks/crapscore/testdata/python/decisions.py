# One small function for each rule that adds to the complexity.
# Each comment gives the complexity, and the tested paths of the calls in main.py.
# This file has only functions, so it has no module <main>.


# The example of NIST SP 500-235, section 5.2. It is wrong if only one of the conditions is true.
# Complexity 3. The calls give true and true, and false and false: each branch, but only 2 of 3 paths.
def nist(first, second, a):
    if first:
        a = a + 1
    if second:
        a = a - 1
    return a


# "if" and "elif": complexity 3, 3 paths.
def grade(n):
    if n < 0:
        return "minus"
    elif n == 0:
        return "zero"
    else:
        return "plus"


# A conditional expression: complexity 2. One call gives 1 path.
def sign(n):
    return "minus" if n < 0 else "plus"


# A loop with a condition: complexity 2. "else" of the loop adds 0. No iteration and two iterations give 2 paths.
def halve(n):
    steps = 0
    while n > 1:
        n //= 2
        steps += 1
    else:
        steps += 100
    return steps


# A loop with a constant condition, which counts: complexity 3.
# The condition is never false, so only 2 paths are possible.
def constant(limit):
    n = 0
    while True:
        n += 1
        if n >= limit:
            break
    return n


# The condition assigns a value: complexity 2. One call gives 1 path.
def drain(values):
    items = iter(values)
    total = 0
    while (n := next(items, None)) is not None:
        total += n
    return total


# A loop over a list with two conditions: complexity 4. "continue", "break", and "else" of the loop add 0.
# An empty list, a hit, a miss, and a skipped value give 4 paths.
def search(values, wanted):
    for value in values:
        if value is None:
            continue
        if value == wanted:
            break
    else:
        return "missing"
    return "found"


# "and" in a condition: complexity 3. The first part is never false: 2 paths.
def both(first, second):
    if first and second:
        return "both"
    return "not both"


# Two times "or" outside a condition: complexity 3. The result is the value itself, not true or false. 3 paths.
def first_true(a, b, c):
    return a or b or c


# "not" adds 0: complexity 3. The three ways through the condition give 3 paths.
def neither(first, second):
    if not (first or second):
        return "neither"
    return "one"


# Two comparisons outside a condition. Only the left one is a decision: complexity 2, 2 paths.
def between(low, value, high):
    return low < value < high


# Three comparisons in a condition: complexity 4. Each one is false once, and all are true once: 4 paths.
def rising(a, b, c, d):
    if a < b < c < d:
        return True
    return False


# The value in the middle must be read only once: complexity 2. One call gives 1 path.
def ordered(readings):
    return next(readings) < next(readings) < next(readings)


# A decision inside a text: complexity 2, 2 paths.
def label(name):
    return f"<{name or 'none'}>"


# A comprehension with "for" and "if": complexity 3. An empty list, a kept value, and a value left out give 3 paths.
def positives(values):
    return [value for value in values if value > 0]


# A comprehension with two "for": complexity 3, 3 paths.
def pairs(left, right):
    return {(x, y) for x in left for y in right}


# A comprehension with a conditional expression: complexity 3. One call gives 1 path.
def parity(numbers):
    return {n: "odd" if n % 2 else "even" for n in numbers}


# A comprehension with two comparisons in its "if": complexity 4.
# A value inside, one below, one above, and an empty list give 4 paths.
def inside(values):
    return [value for value in values if 0 < value < 9]


# The generator expression is a module of its own: complexity 1 and 3.
# It gives all its values in both calls: an empty list, and one value of each kind. So it has 2 paths.
def squares(values):
    return sum(value * value for value in values if value)


# "any" stops at the first even number, before the generator expression gave all its values.
# So has_even has 1 path, and its generator expression has complexity 2 and 0 paths: 2^3 / 2 + 2 = 6.
def has_even(values):
    return any(value % 2 == 0 for value in values)


# A "match" with two branches and the implicit one: 3 outcomes, complexity 3.
# Two values for one branch are one outcome. The implicit branch never runs: 2 paths.
def day(n):
    match n:
        case 1:
            return "Monday"
        case 6 | 7:
            return "weekend"
    return "work"


# A "match" with 3 branches adds 2, and the guard adds 1: complexity 4.
# The guard is true, the guard is false, the second branch, and the default branch give 4 paths.
def form(value):
    match value:
        case [x] if x > 0:
            return "one"
        case [x, y]:
            return "two"
        case _:
            return "other"


# A "match" with 9 branches and the implicit one: complexity 10. 4 of them run: 4 paths, score 6^3 / 10 + 10.
def month(n):
    name = "late"
    match n:
        case 1:
            name = "January"
        case 2:
            name = "February"
        case 3:
            name = "March"
        case 4:
            name = "April"
        case 5:
            name = "May"
        case 6:
            name = "June"
        case 7:
            name = "July"
        case 8:
            name = "August"
        case 9:
            name = "September"
    return name


# No call. Complexity 5 and 0 paths give a score of exactly 30, which is within the limit.
def five(a, b, c, d):
    if a and b and c and d:
        return True
    return False


# No call. Complexity 6 and 0 paths give a score of 42.
def six(a, b, c, d, e):
    if a and b or c and d or e:
        return True
    return False
