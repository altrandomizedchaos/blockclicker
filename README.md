# BlockClicker

A block-coding autoclicker for Windows 10 and 11 (64-bit).

- `BlockClicker.exe` is the whole app. Nothing to install.
- Scripts save by themselves to `%APPDATA%\BlockClicker\scripts`. Deleted ones move to `%APPDATA%\BlockClicker\deleted`.
- F6 starts and stops the open script from any program. Change it in Settings.
- Programs that run as administrator ignore input from normal apps. To control one, right-click BlockClicker and choose "Run as administrator".
- Pictures and sounds you add are kept in `%APPDATA%\BlockClicker\files`, and values that blocks remember in `memory`.
- 3D tracking is experimental and off until you turn on "Experimental blocks" in Settings. While it records, it looks at a small copy of the picture and at the movement keys, Space, Shift and Ctrl. It keeps no pictures. The estimated world is only saved, in `worlds`, when you choose Save.

## Building from source

Needs Go and Node.js.

    cd ui && npm install && sh build.sh && cd ..
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o BlockClicker.exe .

`screens.go` draws the mini screens and effects, `screens_windows.go` shows them, `blocks_more.go` runs the screen, sound and list blocks, `sim.go` is the pretend computer that previews run on, `find.go` finds images on the screen, `dot_windows.go` draws the draggable dot and captures the screen, `compile.go` turns blocks into quick functions, `ops.go` holds the blocks that only calculate, `engine.go` runs scripts, `backs.go` paints the backgrounds, `text.go` and `draw.go` draw text and shapes, `vision.go` follows details in the picture, `track.go` turns them into a path and a 3D world, `world.go` records, keeps and answers questions about worlds, `backend_windows.go` sends the input, `store.go` saves, and `ui/src/blocks.js` and `ui/src/more.js` define the blocks. `ui/src/looks.js` holds the skins and backgrounds, `ui/src/motion.js` the animated backgrounds and the clock that moves them, `ui/src/moving.js` the moving versions of the normal backgrounds, and `ui/src/alive.js` the animated block skins. `back_parts.go` paints the pieces that `moving.js` puts together.
`testdata/blocks.json` holds every block as the editor sends it, for `TestEveryBlock`.
The `.syso` file holds the icon and manifest; rebuild it with `go-winres make --arch amd64` after changing `winres/`.

Uses Blockly (Apache 2.0) and go-webview2 (MIT).

## Publishing an update

1. Raise `version` in `update.go`.
2. Run `sh release.sh "What changed"`. It writes the new app and `latest.json` into `release/`.
3. Put both files on the `updates` branch. Every installed copy finds them within six hours, or at its next launch, and asks before updating.
