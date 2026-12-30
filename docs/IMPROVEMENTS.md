# What MuseFlow can learn from Echo Music Desktop

Compared on 29 December 2026 with the source of Echo Music Desktop 1.1.1
(commit `cc8ee5d`) and, for speed and memory, the installed 1.0.1. "Echo does"
comes from reading its code, not from using every feature. Sizes are a rough
guess at the work.

## The eight worth doing: done on 29 December 2026

| # | Improvement | How it works in MuseFlow |
|---|-------------|--------------------------|
| 1 | Survive a failure while drawing the screen | A card says what broke, with Play/Pause, Copy details and Back to Home. A fault inside a custom painting routine is still not covered. |
| 2 | Keep songs already played | Up to 1 GB by default, least lately played removed first; works offline. |
| 3 | Show the last Home at once | The feed and the personal rows are saved and replaced as new ones arrive. |
| 4 | Keep `yt-dlp` current | Checked daily; updated on request or automatically, checksum verified. |
| 5 | Playback details | In the player's More menu. The audio address is never shown. |
| 6 | Audio quality choice | Best, Medium, Data saver or Lowest. |
| 7 | Zoom the whole interface | 80 to 125 percent, limited by the window's width. |
| 8 | More tests | From about 140 to 150 test functions. Echo has 623. |

## Only if wanted

These need an account or a large amount of work.

- Podcasts.
- Playing audio with the signed-in account, for Premium's higher bit rate. It
  hands the session to yt-dlp, whose own documentation warns that accounts used
  this way can be banned.
- Lossless audio from extension servers: left out, as such relays usually pass
  on paid services' music without a licence.

Done since, from Echo's settings: Last.fm scrobbling, Discord status, AI
control, skipping disliked and AI-made songs, changeable shortcuts, loudness
levels, simple equaliser, palettes and the desktop options.

## Done before that

- Thirty seconds of audio kept ready, as Echo does, so a pause in the network
  is not heard.

## Not to copy

Echo includes analytics and crash-reporting services (PostHog, Sentry, Google
Analytics). MuseFlow sends nothing of the kind.

## Where MuseFlow does more

- An address is checked at the song's last byte, so the refusals YouTube gives
  some visitors are caught before playing.
- A spare copy of the library, lyrics in English letters and in translation,
  Wrapped, ambient mode, and control from a phone's browser.
