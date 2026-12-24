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

# "start-black" and the like wait at a still menu for Enter or a click.
func _input(event: InputEvent) -> void:
	if not mode.begins_with("start") or not event.is_pressed():
		return
	if event is InputEventMouseButton or event is InputEventKey and event.keycode == KEY_ENTER:
		mode = mode.trim_prefix("start").trim_prefix("-")
		print("the candy opens")
		if mode == "crash":
			OS.crash("out of sugar")
		if mode == "black":
			RenderingServer.set_default_clear_color(Color.BLACK)

func _process(delta: float) -> void:
	if mode.begins_with("start"):
		return
	t += delta
	queue_redraw()

func _draw() -> void:
	if mode != "black":
		draw_circle(Vector2(320 + 200 * sin(t), 200), 40, Color("ff69a0"))
