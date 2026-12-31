local Account = {}
Account.__index = Account

function Account.new(start)
  return setmetatable({ balance = start or 0 }, Account)
end

-- The name of a method has a point: Account.deposit.
function Account:deposit(amount)
  if amount <= 0 then error('no amount', 0) end
  self.balance = self.balance + amount
  return self
end

function Account:total() return self.balance end

return Account
