-- LuaJIT permits "goto", but no rule names it.
local function sum(list)
  local total = 0
  for _, n in ipairs(list) do
    if n < 0 then
      goto continue
    end
    total = total + n
    ::continue::
  end
  return total
end

return sum
