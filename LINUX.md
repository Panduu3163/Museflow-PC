# MuseFlow on Linux

Notes for building and testing the Linux version. To install it, see the
[README](README.md).

## Build

Go 1.27.3 or later is needed. On Linux:

```sh
go tool mygo build -platform linux/amd64
```

The program, a `.deb` and a `.tar.gz` are written to `dist/linux-amd64/`. A
program built this way has no licence texts beside it, so do not publish it.

The packages that are published are built on Windows, with PowerShell:

```powershell
. .\tools\Use-MuseFlowGoEnvironment.ps1
.\tools\Build-Linux.ps1
```

This puts the licence texts inside and, with `tools/fixmodes`, marks the program
as one that can be run, which Windows cannot do by itself.

A PC that keeps Go elsewhere can say so in `tools\local.ps1` (and
`tools/local.sh` for `tools/env.sh`), which are not committed.

## Run

The `.deb` depends on `ffmpeg`, ALSA, `libsecret` and the Ayatana tray library.

The library and settings are kept in `~/.config/MuseFlow`; `--data-dir <dir>`
uses another folder.

`yt-dlp` is optional. A copy at `~/.config/MuseFlow/resolver/yt-dlp` (the
release file `yt-dlp_linux`) is found first and MuseFlow can keep it current.
One in `/opt` cannot be replaced, so it is used but not looked after.

## Test

```sh
go test ./...
```

The race check needs a C compiler and takes a long while, most of it in
`internal/app`, so give it time:

```sh
CGO_ENABLED=1 go test -race -timeout 150m ./...
```

## What differs from Windows, and why

| Where | What | Why |
| --- | --- | --- |
| `selfupdate`, `updates.go` | Updates look for a `.deb` and open its page | Windows runs a setup program |
| `signin` | Browsers by their Linux names, snap and Flatpak; the sign-in profile in a shared folder; `--password-store=basic` | Sandboxed browsers cannot see `/tmp`; the keyring may not be ready |
| `platform.go` and the views that use it | Words about the computer, starting at login, closing the sign-in window and the keyring | Windows words would be wrong here |
| `system.go`, `run.go`, `shell.go`, `chrome.go`, `mini.go` | "Tray player" in the tray menu, window buttons on either side, the login entry | GNOME tray icons report no clicks; GNOME places window buttons itself |
| `outputs.go`, `third_party/oto` | A PulseAudio/PipeWire output picker | The audio library lists no outputs on Linux |
| `virgl_linux.go` | Rewrites one shader line | virgl, in virtual machines, blurs lyrics away without it |
| `run.go`, `tools.go`, `toolup` | yt-dlp under its Linux name; a copy in the data folder comes first | It is a different release file, and `/opt` cannot be written |
| `mygo.json`, `tools/Build-Linux.ps1`, `tools/fixmodes` | The `.deb`'s dependencies and file modes | A `.deb` built on Windows would not run |

A release on GitHub counts as an update on Linux only if it holds
`museflow_<version>_<arch>.deb`, so that file must not be renamed.

## Limits on Linux

- The mini player does not stay above other windows (Wayland does not allow it).
- The tray player opens in the middle of the screen, with square corners: the
  desktop does not say where the icon is.
- The sign-in window is not closed by itself.
- A click on the tray icon opens its menu, and there are no taskbar preview
  buttons.
- GNOME asks once before it accepts the global key.
- Unplugging the output in use pauses the music (the desktop does that).
- Keys (sign-in, Last.fm, translation) need a keyring. Ubuntu makes one at a
  password login; with automatic login it asks for a password instead.

## How far it has been tried

On Ubuntu 26.04 (GNOME, Wayland) in a virtual machine. Not yet on a real Linux
computer, on an older release or on another desktop.

Which features of the Android app neither PC version has yet is listed in
[docs/ANDROID-GAPS.md](docs/ANDROID-GAPS.md).
