# deadonboot

You packaged your game. Does it start?

deadonboot opens the build once, looks at the screen, and tells you: it boots, the build is broken, or this computer is the problem.

[繁體中文](README.zh-TW.md)

```
$ deadonboot ./build/linux

✗ The build is broken.
  linux
  Godot, Linux · Linux, OpenGL 4.5, llvmpipe · window after 0.4 s · watched for 10.4 s

Wrong with the build
  The game asks for a file that is not in the build
      res://art/hero.png
    Add it to the files your engine exports, or remove what asks for it.

deadonboot-report/report.html
```

There is nothing to script and nothing to add to your game. Point it at a folder, a `.zip`, a program or an `index.html`.

## What it catches

| | |
|---|---|
| **Black screen** | The window is there, and it stays black or a single colour |
| **Crash** | The game crashes, ends with an error, or just closes |
| **Missing parts** | Files, libraries, a `.pck` or a `_Data` folder that did not make it into the build |
| **Wrong capitals** | `art/hero.png` in the code, `Art/Hero.png` in the build: fine on Windows, missing on Linux and on most web hosts |
| **Someone's own folder** | A path such as `C:\Users\…\hero.png` |
| **Stuck** | No window, a window that stops answering, or an error after which nothing moves |

It can also press start for you, and tell you whether the game still works after that:

```
$ deadonboot --play "enter, wait 2s, click 50% 70%" ./build/linux

✗ The build is broken.

What happened
  The screen is black
  It started well. This came after the steps that were played
      enter, wait 2s, click 50% 70%
```

You get `report.html` with pictures, the reason and the game's own output, plus `report.json`, `log.txt` and the pictures as files.

## Broken game, or weak computer?

Build servers have no graphics card. Many good games do not start there, so "it crashed on the server" says little.

deadonboot measures the computer first. It shows a test picture of its own and reads it back, and it asks which graphics the computer has. When a game then fails, it calls the build broken only if the computer cannot be the reason. Otherwise the answer is **cannot tell**, with what is missing.

| Exit code | Meaning |
|---|---|
| 0 | It boots |
| 1 | The build is broken |
| 3 | Cannot tell: this computer may be the reason |
| 2 | Wrong usage |

To get a clear answer on a weak computer, also give it a build that you know works, such as your last release:

```sh
deadonboot --control ./last-release ./build
```

If yours fails and that one starts, the computer is fine and your build is what changed. If both fail, blame the computer.

## Install

You need [Go](https://go.dev/dl/) 1.27.5 or newer.

```sh
go install github.com/jackychenlu/deadonboot@latest
```

Then, for each kind of build:

| Build | Where | Also needed |
|---|---|---|
| Web | Linux, Windows, macOS | Chrome or Chromium |
| Linux | Linux | `Xvfb`. With `glxinfo` it can also measure the graphics. On Debian and Ubuntu: `apt install xvfb mesa-utils` |
| Windows | Windows, on a desktop that is not locked | nothing |
| Windows | Linux | `Xvfb` and Wine |

## Use

```sh
deadonboot ./build                      # a folder; it finds the game
deadonboot gumdrop.zip                  # exactly what players download
deadonboot ./build -- --level 3         # arguments for the game
deadonboot --lang zh-TW --out report ./build
```

| Option | What it does |
|---|---|
| `--play STEPS` | What to press once the game has started. See below |
| `--control BUILD` | A build that is known to work, started when yours fails |
| `--watch 10s` | How long to watch once there is a picture, and once more after the last step |
| `--wait 45s` | How long a picture may take to appear |
| `--strict` | Warnings fail the build too |
| `--json` | Print the result as JSON |
| `--out DIR` | Where the report goes |
| `--lang en`, `--lang zh-TW` | Language of the report |

### Press start

Many builds show their menu and break one step later. `--play` takes a list of steps with commas between them:

| Step | What it does |
|---|---|
| `enter`, `space`, `a`, `f1` | Presses a key for a quarter of a second: letters, digits, `f1` to `f12`, arrows (`up`, `down`, `left`, `right`), `esc`, `tab`, `shift`, `ctrl`, `alt`, `backspace`, `delete`, `home`, `end`, `pageup`, `pagedown` |
| `hold right 2s` | Keeps a key down |
| `click`, `click 50% 70%` | Clicks in the middle, or at a place measured from the left and the top of the picture |
| `wait 3s` | Waits. Without it, half a second passes between two steps |

The steps begin once the game has passed the normal check. The report has a picture of what each step led to. If nothing on a still screen changes, it says so. A game that closes after the steps counts as broken, so leave out the ones that quit it.

In GitHub Actions:

```yaml
- run: sudo apt-get update && sudo apt-get install -y xvfb mesa-utils
- run: go install github.com/jackychenlu/deadonboot@latest
- run: ~/go/bin/deadonboot ./build
- uses: actions/upload-artifact@v4
  if: always()
  with: { name: boot-report, path: deadonboot-report }
```

## Good to know

- **It runs the game.** Only check builds that you trust. On Linux the game gets a hidden screen and an empty home folder, but it is not locked in.
- **It does not play by itself.** With `--play` it does the steps you wrote, blindly and at fixed times. It has no gamepad and no touch. A game that breaks in level 2 still boots.
- **A picture is not proof that it looks right.** Any picture with more than one colour counts, pink missing textures included.
- **On Linux it always draws without a graphics card**, because the hidden screen has none.
- **On Windows the game's window comes to the front** while it is checked. Leave the computer alone for those seconds. `--play` uses the real mouse and keyboard there, and stops if another window is in front.
- **On Windows some engines ignore the empty settings folder** and use the real one.
- **A frozen window is noticed on Windows and on the web.** On Linux it shows only as a picture that never moves.
- **Web games are served from this computer**, with the right headers. Whether your host sends them is a job for [stuckat90](https://github.com/jackychenlu/stuckat90).
- To record a game being played, see [playtape](https://github.com/jackychenlu/playtape).

## What has been tried

This is a first version. Everything below was run by automated tests on 23 and 24 December 2026. No person has tried it by hand, on their own game or otherwise.

| | |
|---|---|
| Linux builds | Ran on Ubuntu 24.04 without a graphics card: a small test game in 20 good and broken forms, LÖVE 11.5 and Godot 4.8 |
| Windows builds in Wine | Ran in Wine 9 with the test game. Godot 4.8 crashes in that Wine before it draws; the answer was "cannot tell", as it should be |
| Windows builds on Windows | Ran on Windows Server 2025, on GitHub's servers, with the test game. These have no graphics card and only OpenGL 1.1, so a black screen is "cannot tell" there until you add `--control` |
| Web builds | Ran in Chrome on Linux and Windows, on GitHub's servers, with small test pages, WebGL 2 included. No page exported from Godot or Unity yet |
| `--play` | Ran with the test game on Linux, in Wine and on Windows Server 2025, with test pages in Chrome, and with LÖVE 11.5 and Godot 4.8 on Linux. Keys and clicks arrived in each. A held key was tried with the test game only. Not tried with raw input or DirectInput, or on a desktop that someone is using |
| Unity, Unreal, GLFW, SDL | Not started. Their error messages are recognised from sample lines only |
| A computer with a graphics card, a home edition of Windows, macOS, ARM | Not tried |
| The look of the report page | Opens in Chrome. No person has looked at it |

## Tests

```sh
go test ./...
```

Tests that need something you do not have are skipped. `DEADONBOOT_GODOT` is the path of Godot 4 for its tests. Without Chrome, `cd test/fakechrome && npm ci` installs a stand-in, and `DEADONBOOT_CHROME=$PWD/test/fakechrome/fakechrome.mjs` uses it. The stand-in is not a browser: it cannot show that anything works in Chrome.

MIT license.
