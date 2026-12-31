local M = {}

function M.halves(n)
  local count = 0
  while n > 1 do
    n = math.floor(n / 2)
    count = count + 1
  end
  return count
end

-- The condition of "until" reads a local variable of the body. One call: tested paths 1 of 2.
function M.digits_until_zero(n)
  local count = 0
  repeat
    local digit = n % 10
    n = math.floor(n / 10)
    count = count + 1
  until digit == 0
  return count
end

-- A constant condition is a decision too: complexity 3.
-- The false outcome never occurs. Each row is (1, loop true, loop false, if true, if false).
-- The rows are (1, 1, 0, 1, 0), (1, 3, 0, 1, 2) and (1, 4, 0, 1, 3). Only 2 of them are independent.
function M.next_power(limit)
  local power = 1
  while true do
    if power > limit then return power end
    power = power * 2
  end
end

-- A loop over a range of numbers: next number or end.
function M.sum_to(n)
  local sum = 0
  for i = 1, n do sum = sum + i end
  return sum
end

-- A range with a step. The call 0 has no number.
function M.countdown(n)
  local text = ''
  for i = n, 1, -1 do
    text = text .. i
  end
  return text
end

function M.join(list)
  local text = ''
  for _, part in ipairs(list) do text = text .. part end
  return text
end

-- Loop and "if": complexity 3. Each row is (1, next, end, if true, if false).
-- The rows are (1, 2, 1, 0, 2), (1, 2, 0, 1, 1) and (1, 0, 1, 0, 0): tested paths 3.
function M.sum_until(list, limit)
  local sum = 0
  for _, n in ipairs(list) do
    if n > limit then break end
    sum = sum + n
  end
  return sum
end

-- "while" and "and": complexity 3. Each row is (1, left true, left false, loop true, loop false).
-- The rows are (1, 3, 0, 2, 1) and (1, 2, 1, 2, 1): tested paths 2.
function M.steps(n, limit)
  local count = 0
  while n > 0 and count < limit do
    n = n - 1
    count = count + 1
  end
  return count
end

return M
