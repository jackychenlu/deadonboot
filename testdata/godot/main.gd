extends Node2D

# A small game for deadonboot's tests. The first user argument picks a fault.
var mode := "ok"
var t := 0.0

func _ready() -> void:
	RenderingServer.set_default_clear_color(Color("18142e"))
	var args := OS.get_cmdline_user_args()
	if args.size() > 0:
		mode = args[0]
	match mode:
		"black":
			RenderingServer.set_default_clear_color(Color.BLACK)
		"missing-file":
			load("res://art/hero.png")
		"script-error":
			var candy: Object = null
			candy.call("melt")
		"crash":
			OS.crash("out of sugar")

func _process(delta: float) -> void:
	t += delta
	queue_redraw()

func _draw() -> void:
	if mode != "black":
		draw_circle(Vector2(320 + 200 * sin(t), 200), 40, Color("ff69a0"))
