-- The code outside each function has a loop, "and" and "or": complexity 4.
-- It runs only once: tested paths 1.
local options = {}
for _, name in ipairs({ 'port', 'size' }) do
  options[name] = name == 'port' and 25 or 10
end

return { option = function(name) return options[name] end }
