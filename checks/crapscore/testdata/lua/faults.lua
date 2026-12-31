local M = {}

-- A direct call of "error" is an exit: tested paths 2.
function M.parse(text)
  if text == 'bad' then error('bad text', 0) end
  return tonumber(text)
end

-- The value of the fault is a table.
function M.fails(code)
  error({ code = code })
end

-- The fault of parse passes through this module, so the call "bad" is no path. Tested paths 1.
function M.is_big(text)
  local value = M.parse(text)
  if value > 10 then return true end
  return false
end

-- The fault comes from the value of the return statement, so this call is no path. Tested paths 1.
function M.parse_or_zero(text)
  if text == '' then return 0 end
  return M.parse(text)
end

-- "assert" is a call of a library. Its fault is no exit, so the call -1 is no path.
-- Complexity 2, tested paths 1.
function M.root(n)
  local sign = 'plus'
  if n < 0 then sign = 'minus' end
  assert(sign == 'plus', 'no root')
  return math.sqrt(n)
end

function M.protected(text)
  local is_done, result = pcall(M.parse, text)
  if is_done then return result end
  return 'fault: ' .. result
end

-- The function without a name is a module of its own: guarded/1. Its direct "error" is an exit.
-- guarded: complexity 1. guarded/1: complexity 2, tested paths 2.
function M.guarded(n)
  return pcall(function()
    if n < 0 then error('negative', 0) end
  end)
end

return M
