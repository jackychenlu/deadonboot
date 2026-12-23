-- A small game for deadonboot's tests. The first argument picks a fault.
local mode, t = "ok", 0

function love.load(args)
  mode = args[1] or "ok"
  if mode == "missing-file" then love.graphics.newImage("art/hero.png") end
  if mode == "script-error" then local candy; candy.sugar = 1 end
end

function love.update(dt) t = t + dt end

function love.draw()
  if mode == "black" then return end
  love.graphics.clear(0.09, 0.08, 0.18)
  love.graphics.setColor(1, 0.41, 0.63)
  love.graphics.circle("fill", 320 + 200 * math.sin(t), 200, 40)
end
