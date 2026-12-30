# Third-party notices

MuseFlow for PC is GPL-3.0 (see `LICENSE`). It links or includes the work below.
A release that ships a binary must carry the full text of each licence.

## Go modules in the program

| Module | Version | Licence |
| --- | --- | --- |
| github.com/egoist/mygo | 0.11.1 | MIT |
| github.com/ebitengine/oto/v3 | 3.5.1 | Apache-2.0 |
| github.com/ebitengine/purego | 0.11.1 | Apache-2.0 |
| github.com/jfreymuth/pulse (Linux) | 0.1.3 | MIT |
| github.com/go-text/typesetting | 0.3.5 | Unlicense or BSD-3-Clause |
| golang.org/x/image, net, sys, text | 0.49.0, 0.59.0, 0.51.0, 0.45.0 | BSD-3-Clause |

## Assets in the program

| Asset | Licence | Text |
| --- | --- | --- |
| Plus Jakarta Sans | SIL OFL 1.1 | `internal/assets/fonts/PlusJakartaSans-OFL.txt` |
| Anton | SIL OFL 1.1 | `internal/assets/fonts/Anton-OFL.txt` |
| Phosphor Icons | MIT | `internal/assets/fonts/Phosphor-LICENSE.txt` |
| Mood and genre pictures (`internal/assets/cards`) | From the MuseFlow Android app, made there with Google's image models | |

The MuseFlow logo and navigation icons come from the MuseFlow Android app
(GPL-3.0), as do the player backgrounds, motion values, lyric focus and mixes,
rewritten here in Go.

## Online services

YouTube Music is reached as its web and visionOS players reach it. MuseFlow is
not made or endorsed by YouTube or Google. Lyrics come from LyricsPlus,
BetterLyrics, [LRCLIB](https://lrclib.net), KuGou, SimpMusic and YouTube Music.
Spotify links are read from its public embed pages. MuseFlow is not made or
endorsed by Spotify.

## Programs run as separate programs

`ffmpeg` and `ffprobe`, and `yt-dlp` with `deno` or `node` when present. A
build from source finds them on the PC. The installer puts FFmpeg (GPL-3.0),
yt-dlp and Deno (MIT) beside the program, and their licences in its `licences`
folder (see `tools/licences/PROGRAMS.txt`).

Echo Music Desktop (GPL-3.0) was studied for how a player on this stack is
built, including how it asks YouTube Music, and several settings follow its
behaviour. Its equaliser preset curves (internal/player/sound.go) are taken
from it, rounded to whole decibels.

## Lyrics services

The addresses and reply formats of LyricsPlus, BetterLyrics, KuGou and
SimpMusic are read as MuseFlow for Android reads them.

## oto (patched copy)

`third_party/oto` is oto 3.5.1 by the Oto Authors, under the Apache License 2.0
(its LICENSE is beside it). MuseFlow changed `driver_wasapi_windows.go` and
added `devices_windows.go` and `devices_other.go`, so that the output device
can be chosen. The Android and games-console drivers and the tests are
left out of the copy.

For Linux, MuseFlow also added `devices_pulse.go` with its test and changed
`devices_other.go` and `driver_pulseaudio_unix.go`, to list and choose
PulseAudio and PipeWire outputs. The Linux `.deb` bundles no other program: it
depends on the system's `ffmpeg`, and uses `yt-dlp` if the system has one.
