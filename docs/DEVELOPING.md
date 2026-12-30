# Working on MuseFlow

This describes the Windows version. To build and test on Linux, see
[LINUX.md](../LINUX.md).

## Build and test

Go 1.27.3 or later is needed. The build scripts use the Go on the PATH. A PC that
keeps Go, FFmpeg or NSIS elsewhere can say so in `tools\local.ps1` (and
`tools/local.sh` for `tools/env.sh`), which are not committed:

```powershell
$env:PATH = 'D:\tools\go\bin;' + $env:PATH
$env:MUSEFLOW_FFMPEG = 'D:\tools\ffmpeg-full_build-shared'
$env:MUSEFLOW_NSIS = 'D:\tools\nsis'
```

```powershell
go test ./...
```

```powershell
go tool mygo build -platform windows/amd64 -skip-installer
```

That writes `dist\windows-amd64\MuseFlow.exe`, with the icon and version from
`mygo.json`.

Optional tests: `MUSEFLOW_ONLINE_TEST=1` asks YouTube Music and LRCLIB.
`MUSEFLOW_AUDIO_TEST=1` plays silence on the sound device.
`MUSEFLOW_BROWSER_TEST=1` briefly opens a browser, with no account.
`MUSEFLOW_SNAPSHOTS=<dir>` with `MUSEFLOW_COVERS=<dir of .jpg>` writes pictures
of the screens.

## Run

`ffmpeg.exe` and `ffprobe.exe` must be on the PATH or beside the program.

The audio of a song is normally asked for directly, as Echo Music does. YouTube
gives some anonymous visitors only the first megabyte of a song, so each address
is checked at its last byte, and another visitor is taken when it is refused.

`yt-dlp` is optional and stands behind that: if it is on the PATH, beside the
program (`resolver\`) or named by `MUSEFLOW_YTDLP`, it is asked up to three
times as the visionOS player and once as it chooses, with `deno`
(`javascript\`) or `node`, and each address is checked the same way. Keep it up
to date: YouTube changes.

```powershell
.\bin\MuseFlow.exe
```

| Flag | Meaning |
| --- | --- |
| `--data-dir <dir>` | Keep the library, covers and log here instead of `%APPDATA%\MuseFlow`. |
| `--folder <dir>` | Add this music folder at start. |

A file named `portable-data-dir.txt` beside the program makes it keep its data
in a `data` folder there.

Keys: Space play or pause, Ctrl+F search, Ctrl+Left and Ctrl+Right change song,
Esc back.

## A copy for development

```powershell
.\tools\Build-Dev.ps1
```

This builds "MuseFlow Dev" into `bin\` and keeps its data in a folder of its own,
`bin\dev-data` unless `-Data` or `MUSEFLOW_DEV_DATA` names another.
It shares nothing with an installed MuseFlow: each has its own data, saved keys,
single running copy and start-with-Windows entry. Work on this one; leave the
installed one to be an ordinary user's.

## Installer

```powershell
.\tools\Build-Installer.ps1
```

This writes `dist\windows-amd64\museflow-setup-<version>-amd64.exe`, the file to
give to other people. It installs for one user without administrator rights,
with FFmpeg, yt-dlp and Deno inside, and nothing from the PC it was built on. It
needs an unpacked "shared" FFmpeg build from
[gyan.dev](https://www.gyan.dev/ffmpeg/builds/) and
[NSIS](https://nsis.sourceforge.io), named with `-FFmpeg` and `-Nsis` or with
`MUSEFLOW_FFMPEG` and `MUSEFLOW_NSIS`. It also needs `yt-dlp.exe` in
`bin\resolver\` and `deno.exe` in `bin\javascript\`, from their releases:
`bin\` is not committed.

The setup program offers a Start menu shortcut, a desktop icon and starting with
Windows, and shows who makes MuseFlow with a link to star it. Its script is
`tools\installer\museflow.nsi`.

## Install from source

```powershell
go tool mygo build -platform windows/amd64 -skip-installer
```

```powershell
.\tools\Install-MuseFlow.ps1
```

This copies the program to `%LOCALAPPDATA%\Programs\MuseFlow` and adds it to
the Start menu; add `-DesktopShortcut` for a desktop icon, or `-Uninstall` to
remove it. Your library, settings and sign-in stay in `%APPDATA%\MuseFlow`.
What the build needs is under Build and test.

## Releasing a new version

The app looks for updates in the releases of
[Museflow-PC](https://github.com/Panduu3163/Museflow-PC/releases), only at tags
that start with `pc-v`.

1. Set the version in `mygo.json` and add its section to
   `internal\assets\changelog.md`.
2. Build the installer here, and the `.deb` from the Linux source.
3. Make a release tagged `pc-v<version>`, attach
   `museflow-setup-<version>-amd64.exe` and `museflow_<version>_amd64.deb`
   without renaming them, and paste that changelog section as the notes.
4. Do not tick **Set as a pre-release**: installed copies pass those over.

Installed copies then offer the new version. On Windows the setup file is
downloaded, checked against the checksum GitHub lists for it, and run.

## Layout

| Folder | Holds |
| --- | --- |
| `internal/app` | Window, state, actions and views |
| `internal/library` | Scanning and the saved library |
| `internal/player` | ffmpeg to sound device, equalizer filters, crossfade |
| `internal/artwork` | Bounded cover cache with background workers |
| `internal/lyrics` | LRC, text, tag and online lyrics; English letters and translation |
| `internal/signin` | The sign-in window and the encrypted session |
| `internal/ytm` | YouTube Music: search, pages, radio, audio addresses, downloads |
| `internal/backdrop` | Colour maths for the player backgrounds |
| `internal/imports` | Links, Spotify, phone backups |
| `internal/remote` | Phone web remote, MuseFlow Connect and its discovery |
| `internal/qr` | The QR code for the remote |
| `internal/theme` | Colours made from the MuseFlow violet |
