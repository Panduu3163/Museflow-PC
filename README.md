<div align="center">

<img src="internal/assets/images/museflow-icon.png" alt="" width="96">

# MuseFlow for Linux

**Music without the noise.** A desktop music player with the look of
MuseFlow 2.0 for Android. This is a beta.

No ads. No payments. No account needed.

[Download](https://github.com/Panduu3163/Museflow-PC/releases) ·
[All features](docs/FEATURES.md) ·
[Linux notes](LINUX.md) ·
[Windows version and screenshots](https://github.com/Panduu3163/Museflow-PC/tree/main)

</div>

## What it is

MuseFlow plays YouTube Music, with or without an account, and the music files on
your computer. It has lyrics that follow the song, a queue that works like the
phone app's, a ten-band equalizer, themes, phone control and more. The
[full list](docs/FEATURES.md) was written for Windows; what differs on Linux is
in the [Linux notes](LINUX.md).

This branch holds the source of the Linux version. The Windows version is on the
[main branch](https://github.com/Panduu3163/Museflow-PC/tree/main).

## Install

Get `museflow_<version>_amd64.deb` from the
[Releases](https://github.com/Panduu3163/Museflow-PC/releases) page, then, in the
folder it was saved to:

```sh
sudo apt install ./museflow_<version>_amd64.deb
```

It needs a 64-bit (x86-64) Debian-based system; `apt` brings ffmpeg and the
other libraries with it. So far it has been tried only on Ubuntu 26.04 (GNOME,
Wayland) in a virtual machine.

To remove it:

```sh
sudo apt remove museflow
```

Your library and settings are kept in `~/.config/MuseFlow`.

MuseFlow tells you when a newer version is out and opens its release page; you
install the new `.deb` the same way.

## Build it

Go 1.27.3 or later is needed. On Linux:

```sh
go tool mygo build -platform linux/amd64
```

The program and the packages are written to `dist/linux-amd64/`. More about
building and testing is in the [Linux notes](LINUX.md).

## Privacy

MuseFlow has no analytics and no account of its own.

- What you search for and play online goes to YouTube Music.
- A song's title and artist go to the lyrics services when its words are looked up.
- Translation, Last.fm and Discord send only what they need, and only once you
  turn them on.
- Once a day it asks GitHub whether there is a newer version. That can be
  switched off.
- Online music can be turned off altogether, leaving a player for your own files.

A YouTube sign-in is kept encrypted on your computer, and MuseFlow never sees
your password.

## Contributors

- Mynul Kabir Nayem ([Panduu3163](https://github.com/Panduu3163)): developer
- Md Sakib Rahman ([Md-Sakib-Rahman](https://github.com/Md-Sakib-Rahman)): tester of MuseFlow for Linux

## Licence

[GPL-3.0](LICENSE). Third-party work is listed in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

MuseFlow is not made or endorsed by YouTube, Google or Spotify.
