-- Calls the example modules with fixed input, in a fixed order. It runs in LuaJIT 2.1.
local folder = debug.getinfo(1, 'S').source:match('^@(.-)[^/]*$')
package.path = folder .. '?.lua;' .. package.path

local Account = require 'account'
local conditions = require 'conditions'
local coroutines = require 'coroutines'
local faults = require 'faults'
local functions = require 'functions'
local loops = require 'loops'
local settings = require 'settings'
require 'plain'

-- The program stops inside this call, so this call and <main> are no paths.
local function stop(code)
  os.exit(code)
end

-- No result is wrong, so there is only one path.
local function check(name, actual, expected)
  if actual ~= expected then
    io.stderr:write(name, ': got ', tostring(actual), ', want ', tostring(expected), '\n')
    stop(1)
  end
end

-- Gives back the value of the fault.
local function fault(call, ...)
  local is_done, value = pcall(call, ...)
  if is_done then return 'no fault' end
  return value
end

check('func', conditions.func(5, true, true), 5)
check('func', conditions.func(5, false, false), 5)
check('sign', conditions.sign(3), 'plus')
check('sign', conditions.sign(-3), 'minus')
check('sign', conditions.sign(0), 'zero')
check('allowed', conditions.allowed(true, false, false), true)
check('allowed', conditions.allowed(false, true, false), true)
check('allowed', conditions.allowed(false, false, false), false)
check('title', conditions.title('ann', true), 'ann s')
check('title', conditions.title(nil, false), 'nobody')
check('opposite', conditions.opposite(true), false)
check('with_one_call', conditions.with_one_call(9), 'f')
check('with_one_call', conditions.with_one_call(8), 'f')

check('halves', loops.halves(1), 0)
check('halves', loops.halves(4), 2)
check('digits_until_zero', loops.digits_until_zero(12), 3)
check('next_power', loops.next_power(0), 1)
check('next_power', loops.next_power(3), 4)
check('next_power', loops.next_power(5), 8)
check('sum_to', loops.sum_to(3), 6)
check('countdown', loops.countdown(3), '321')
check('countdown', loops.countdown(0), '')
check('join', loops.join({ 'a', 'b' }), 'ab')
check('sum_until', loops.sum_until({ 1, 2 }, 10), 3)
check('sum_until', loops.sum_until({ 1, 9 }, 5), 1)
check('sum_until', loops.sum_until({}, 5), 0)
check('steps', loops.steps(9, 2), 2)
check('steps', loops.steps(2, 9), 2)

check('scale', functions.scale({ 1, 2 }), '1 2 ')
check('scale', functions.scale({ 1, 2 }, 3), '3 6 ')
check('pair', select('#', functions.pair(true)), 2)
check('pair', select('#', functions.pair(false)), 2)
check('silent', select('#', functions.silent(true)), 0)
check('silent', select('#', functions.silent(false)), 0)
check('all', select('#', functions.all(1, nil, nil)), 3)
check('first', select('#', functions.first(1, 2)), 1)
check('spread', select('#', functions.spread({ 7 })), 3)
check('adder', functions.adder(1)(2)(3), 6)
check('adder', functions.adder(1)(2)(), 3)
check('outer', functions.outer(5), 5)
check('other', functions.other(5), 6)
check('nest', functions.nest(1), '1')
check('start', functions.handlers.start(), 'started')
check('stop', functions.handlers.stop(false), 'stopped')
check('stop', functions.handlers.stop(true), 'killed')

check('parse', faults.parse('7'), 7)
check('parse', fault(faults.parse, 'bad'), 'bad text')
check('fails', fault(faults.fails, 4).code, 4)
check('is_big', faults.is_big('5'), false)
check('is_big', fault(faults.is_big, 'bad'), 'bad text')
check('parse_or_zero', faults.parse_or_zero(''), 0)
check('parse_or_zero', fault(faults.parse_or_zero, 'bad'), 'bad text')
check('root', faults.root(9), 3)
check('root', fault(faults.root, -1) == 'no fault', false)
check('protected', faults.protected('7'), 7)
check('protected', faults.protected('bad'), 'fault: bad text')
check('guarded', select(2, faults.guarded(-1)), 'negative')
check('guarded', faults.guarded(1), true)
check('fault', fault(conditions.opposite, true), 'no fault')

local account = Account.new()
check('Account.deposit', account:deposit(5):total(), 5)
check('Account.deposit', fault(account.deposit, account, 0), 'no amount')
check('Account.new', Account.new(3):total(), 3)

local early = coroutine.wrap(coroutines.relay)
local late = coroutine.wrap(coroutines.relay)
check('relay', early(true), 'waits')
check('relay', late(false), 'waits')
check('relay', early(), 'early end')
check('relay', late(), 'late')
local values = coroutines.values(2)
check('values', values(), 1)
check('values', values(), 2)
check('values', values(), nil)
check('values', coroutines.values(3)(), 1)

check('option', settings.option('port'), 25)
check('plain_double', plain_double(2), 4)
check('plain_half', plain_half(4), 2)

stop(0)
