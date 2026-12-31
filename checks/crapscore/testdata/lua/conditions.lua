-- The code outside each function is the module <main>. "return M" is its exit.
local M = {}

-- The example of NIST SP 500-235, section 5.2: two decisions in sequence, complexity 3.
-- The calls true, true and false, false execute each statement and each branch, but only 2 paths.
function M.func(a, condition1, condition2)
  if condition1 then a = a + 1 end
  if condition2 then a = a - 1 end
  return a
end

-- "if" and "elseif": complexity 3. Three calls take the three ways.
function M.sign(n)
  if n > 0 then
    return 'plus'
  elseif n < 0 then
    return 'minus'
  else
    return 'zero'
  end
end

-- "if", "or" and "and": complexity 4. "not" adds 0.
-- Tested paths 3: (true, -, false), (false, true, false), (false, false, -).
function M.allowed(user, admin, blocked)
  if (user or admin) and not blocked then
    return true
  end
  return false
end

-- Four operators that give a value: complexity 5. Tested paths 2.
function M.title(name, short)
  local text = name or 'nobody'
  local mark = short and 's'
  return mark and text .. ' ' .. mark or text
end

function M.opposite(flag) return not flag end

-- Complexity 6 and no call: the score is 42, above the limit.
function M.without_call(n)
  if n > 5 then return 'f' end
  if n > 4 then return 'e' end
  if n > 3 then return 'd' end
  if n > 2 then return 'c' end
  if n > 1 then return 'b' end
  return 'a'
end

-- Complexity 6 and one tested path: the score is 26.83, within the limit.
-- Two equal calls are one path.
function M.with_one_call(n)
  if n > 5 then return 'f' end
  if n > 4 then return 'e' end
  if n > 3 then return 'd' end
  if n > 2 then return 'c' end
  if n > 1 then return 'b' end
  return 'a'
end

return M
