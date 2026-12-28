# executables

Cross-platform compiled binaries for **ee14play** (a WAV/MP3 audio player with a
waveform display and band filter, built with Go and Ebiten).

## Folder layout

```
executables/
├── compile.bat          # Windows batch build script
├── compile.sh           # Bash build script (Linux / macOS)
├── README.md            # this file
├── windows/
│   └── amd64/
│       └── ee14play.exe   # Windows 64-bit
├── linux/
│   ├── amd64/
│   │   └── ee14play       # Linux 64-bit (x86_64)
│   ├── arm64/
│   │   └── ee14play       # Linux ARM64 (Raspberry Pi 4 / 5, 64-bit OS)
│   └── arm/
│       └── ee14play       # Linux ARM v7 (Raspberry Pi 3, 32-bit OS)
└── macos/
    ├── amd64/
    │   └── ee14play       # macOS Intel (x86_64)
    └── arm64/
        └── ee14play       # macOS Apple Silicon (M1/M2/M3)
```

## Building from source

### Windows (run in PowerShell or cmd)

```bat
cd executables
compile.bat
```

Optionally pass the project root as an argument:

```bat
compile.bat "C:\path\to\ee14play"
```

### Linux / macOS

```bash
cd executables
chmod +x compile.sh
./compile.sh
```

Or:

```bash
bash compile.sh /path/to/ee14play
```

## Prerequisites

* Go toolchain (1.20+) installed and on `PATH`.

## Runtime usage

```bash
ee14play [folder-or-audio-file] [flags]
```

Run `ee14play -h` for the full flag list.

## Interface theme

The player starts in the **retro** interface (olive bench case, green scope
screen, LED time readout, white keys that light up in colour while their switch
is on). The original **dark** interface is still built in.

* Press **V** while the player is running to switch back and forth between
  retro and dark. Playback, volume, filter and the current track are kept, and a
  toast in the header shows which interface is now active.
* Start in the old dark interface instead:

  ```bash
  ee14play -theme dark
  ```

* Start in retro explicitly (the default, so only useful to override a
  shortcut): `ee14play -theme retro`.

A Windows shortcut can carry the flag in its *Target* field, e.g.
`"...\ee14play.exe" -theme dark`, so you can keep one icon per interface.

## Cross-compilation notes

Go compiles to all target platforms from a single machine — no cross-compiler
toolchain is needed. The scripts set `GOOS` / `GOARCH` (and `GOARM` for 32-bit
ARM) before invoking `go build`.

* `windows/amd64`  → `GOOS=windows GOARCH=amd64`
* `linux/amd64`    → `GOOS=linux   GOARCH=amd64`
* `linux/arm64`    → `GOOS=linux   GOARCH=arm64`   (Raspberry Pi 4/5, 64-bit)
* `linux/arm`      → `GOOS=linux   GOARCH=arm GOARM=7` (Raspberry Pi 3)
* `macos/amd64`    → `GOOS=darwin  GOARCH=amd64`   (macOS Intel)
* `macos/arm64`    → `GOOS=darwin  GOARCH=arm64`   (macOS Apple Silicon)

The Windows build embeds the application icon via `rsrc_windows_amd64.syso`.
Platform-specific source (`exec_windows.go` vs `exec_other.go`) is selected
automatically by Go build constraints per target.
