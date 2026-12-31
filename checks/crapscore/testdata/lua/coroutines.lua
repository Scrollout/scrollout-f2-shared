local M = {}

-- Two coroutines run at the same time. Each one has its own path: (true, true) and (false, false).
-- Complexity 3, tested paths 2.
function M.relay(early)
  local path = 'late'
  if early then path = 'early' end
  coroutine.yield('waits')
  if early then path = path .. ' end' end
  return path
end

-- values/1 gives a path only if it gave all its values. The call with 3 stops after the first one.
-- values/1: complexity 2, tested paths 1.
function M.values(limit)
  return coroutine.wrap(function()
    for n = 1, limit do coroutine.yield(n) end
  end)
end

return M
