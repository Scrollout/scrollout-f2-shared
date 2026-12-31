# One small function for each way to leave a function, and for each handler.
# Each comment gives the complexity, and the tested paths of the calls in main.py.
import asyncio
import contextlib
import sys


# "return" without a value, and the end of the body: complexity 2, 2 paths.
def add(values, n):
    if n is None:
        return
    values.append(n)


# "raise" outside "try" is an exit: complexity 2, 2 paths.
def positive(n):
    if n <= 0:
        raise ValueError("not positive")
    return n


# The fault of a called function leaves this function if n is 0. This is no exit: complexity 2, 1 path.
def pass_on(n):
    if n < 0:
        return 0
    return positive(n)


# "raise" inside a "try" with a handler is no exit. The call ends at the "return" of the handler.
# Complexity 3: the "if" and the handler. If the handler runs, the "if" does not count for this call.
# So the true outcome of the "if" never counts, and only 2 paths are possible.
def handled(n):
    try:
        if n < 0:
            raise ValueError(n)
        n += 1
    except ValueError:
        return -1
    return n


# The handler does not fit the fault. "raise" is no exit here all the same: complexity 2, 0 paths.
def unmatched():
    try:
        raise KeyError("a")
    except ValueError:
        return 0


# "raise" inside a "try" without a handler is an exit: complexity 2, 2 paths.
def cleaned(log, n):
    try:
        if n < 0:
            raise ValueError("negative")
        return n
    finally:
        log.append("done")


# "raise" inside a handler is outside its "try" block, so it is an exit: complexity 2, 2 paths.
def translated(text):
    try:
        return int(text)
    except ValueError as error:
        raise KeyError(text) from error


# "raise" without a value is the same: complexity 2. Only the handler runs: 1 path.
def raised_again(text):
    try:
        return int(text)
    except ValueError:
        raise


# Two handlers are two decisions: complexity 3. Two types in one handler are one outcome.
# "else" and "finally" add 0. No fault, the first handler, and the second one give 3 paths.
def classified(log, action):
    try:
        value = action()
    except KeyError:
        text = "key"
    except (TypeError, ValueError):
        text = "value"
    else:
        text = f"fine {value}"
    finally:
        log.append("end")
    return text


# A handler for each fault is a decision too: complexity 2. Only the handler runs: 1 path.
def anything(action):
    try:
        return action()
    except:
        return None


# The handler takes back the iterations of the interrupted block: complexity 3.
# No text, one number, and a wrong text give 3 paths. A wrong text after two numbers gives no new path.
def added(texts):
    total = 0
    try:
        for text in texts:
            total += int(text)
    except ValueError:
        total = -1
    return total


# A failed "assert" is an exit, as "raise": complexity 2, 2 paths.
def checked(n):
    assert n > 0, "not positive"
    return n


# A failed "assert" inside a "try" with a handler is no exit: complexity 3.
# The false outcome of the "assert" never counts, so only 2 paths are possible.
def checked_inside(n):
    try:
        assert n > 0
    except AssertionError:
        return 0
    return n


# A function with a decision is permitted inside "finally": complexity 1, and 2 for the function without a name.
# Both outcomes occur: 2 paths.
def finishing(log, n):
    try:
        return n
    finally:
        note = lambda m: "some" if m else "none"
        log.append(note(n))


# "with" adds 0 and stops the fault of the called function. Then the call reaches the last line: complexity 1, 1 path.
def quiet(n):
    with contextlib.suppress(ValueError):
        return positive(n)
    return 0


# Each call is a path of its own: complexity 2, 2 paths in one call from outside.
def depth(n):
    if n == 0:
        return 0
    return 1 + depth(n - 1)


# A generator that gives all its values in both calls: complexity 2. No value and two values give 2 paths.
def countdown(n):
    while n > 0:
        yield n
        n -= 1


# "yield from" adds 0: complexity 1, 1 path.
def framed(n):
    yield "start"
    yield from countdown(n)
    yield "end"


# A generator that ends early, because its only caller takes one value and closes it: complexity 2, 0 paths.
def numbers():
    for n in (1, 2, 3):
        yield n


# Complexity 1, 1 path.
def first_number():
    source = numbers()
    n = next(source)
    source.close()
    return n


# Two calls run at the same time, and each one waits between its two decisions: complexity 3.
# The calls give true and false, and false and true: 2 paths. "await" adds 0.
async def meet(first, second):
    text = ""
    if first:
        text += "first"
    await asyncio.sleep(0)
    if second:
        text += "second"
    return text


# This call is cancelled, so it reaches no exit: complexity 1, 0 paths.
async def wait_forever():
    await asyncio.Event().wait()


# Complexity 1, 1 path.
async def together():
    endless = asyncio.create_task(wait_forever())
    texts = await asyncio.gather(meet(True, False), meet(False, True))
    endless.cancel()
    await asyncio.wait([endless])
    return texts, endless.cancelled()


# A call of a library ends the program. This is no exit: complexity 1, 0 paths.
def stop(code):
    sys.exit(code)
