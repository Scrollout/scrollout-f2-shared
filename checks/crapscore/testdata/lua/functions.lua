local M = {}

-- "or" and the loop: complexity 3. Each row is (1, given, not given, next, end).
-- The rows are (1, 0, 1, 2, 1) and (1, 1, 0, 2, 1): tested paths 2.
function M.scale(list, factor)
  factor = factor or 1
  local text = ''
  for _, n in ipairs(list) do text = text .. n * factor .. ' ' end
  return text
end

-- A function that returns nil as its last value. The number of its values stays 2.
function M.pair(flag)
  if flag then return 1, nil end
  return nil, nil
end

-- No value: "return" alone, and the end of the body.
function M.silent(flag)
  if flag then return end
  M.last = flag
end

function M.all(...) return ... end

-- The parentheses keep only the first value.
function M.first(...)
  return (...);
end

function M.spread(list)
  return unpack(list, 1, 3)
end

-- adder/1 is inside adder, and adder/1/1 is inside adder/1.
function M.adder(first)
  return function(second)
    return function(third) return first + second + (third or 0) end
  end
end

-- "and" and "or": complexity 3. Tested paths 1.
function M.outer(n)
  local function inner(value) return value > 1 and value or 1 end
  return inner(n)
end

-- The second function with the name "inner" in this file: inner#2.
function M.other(n)
  local function inner(value) return value + 1 end
  return inner(n)
end

-- Nested calls of the same module. Each call has its own path:
-- level 0 gives (false, false), and level 1 gives (true, true). Complexity 3, tested paths 2.
function M.nest(level)
  local text = ''
  if level > 0 then text = M.nest(level - 1) end
  if level > 0 then text = text .. level end
  return text
end

-- Functions without a name outside each function: <main>/1 and <main>/2.
M.handlers = {
  start = function() return 'started' end,
  stop = function(hard)
    if hard then return 'killed' end
    return 'stopped'
  end,
}

return M
