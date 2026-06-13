# ytmx

A keyboard-driven YouTube Music terminal client built with
[Bubble Tea](https://github.com/charmbracelet/bubbletea).

The app searches the public YouTube Music catalog through
[`BrookTube`](https://github.com/ghoshRitesh12/brooktube) and plays audio through
an embedded `libmpv` client with `yt-dlp`. It does not log in to YouTube Music
or modify your account/library.

## Requirements

- Go 1.24+
- A C compiler with CGO enabled
- `yt-dlp`
- `libmpv` development headers and shared library

On Debian/Ubuntu:

```sh
sudo apt install libmpv-dev
```

YouTube changes frequently. If searches work but playback reports format or
signature extraction errors, update `yt-dlp` to a current release rather than
using an older distribution package.

## Run

```sh
make run
```

## Last.fm Scrobbling

Scrobbling through [`gobble-fm`](https://github.com/twoscott/gobble-fm) is
optional. [Create a Last.fm API application](https://www.last.fm/api/account/create),
then run ytmx with the credentials:

```sh
export LASTFM_API_KEY="..."
export LASTFM_API_SECRET="..."
make run
```

Type `lastfm-connect` in the search prompt and press Enter, or press `c` while
browsing results. Click `Open Last.fm login`, or press `o` to open it in a
browser. After authorizing ytmx, return to the terminal and press Enter. The
Last.fm session key is saved to `~/.config/ytmx/lastfm-session-key` with
private file permissions. Keep `LASTFM_API_KEY` and `LASTFM_API_SECRET` set
when running ytmx. `LASTFM_SESSION_KEY` can override the saved session key.
The older `go run ./cmd/ytmx lastfm-auth` terminal flow remains available.

After connecting, ytmx greets you with your Last.fm username and scrobble
count. Press `c` again to open the Last.fm account panel, then press `d` to
disconnect. You can also type `lastfm-disconnect` in the search prompt.
Disconnecting removes the locally saved session key but keeps the API
application credentials so you can reconnect later. If `LASTFM_SESSION_KEY`
is set explicitly, unset it before disconnecting. Local disconnect does not
revoke ytmx on Last.fm; revoke access separately from
[Last.fm application settings](https://www.last.fm/settings/applications).

ytmx updates Last.fm's now-playing track when playback starts. Following
[Last.fm's scrobbling rules](https://www.last.fm/api/scrobbling), a track
longer than 30 seconds is scrobbled after half its duration or four minutes,
whichever comes first. Paused time and seeks do not count as listened time.

## Keys

| Key | Action |
| --- | --- |
| `/` | Focus search |
| `enter` | Search or play selected result |
| `j` / `k`, arrows | Move selection |
| `pgup` / `pgdown`, `ctrl+u` / `ctrl+d` | Scroll results |
| `[` / `]` | Fetch previous/next 20 search results |
| `g` / `G`, home/end | Jump to first/last result |
| `space` | Pause/resume |
| `p` / `n` | Play previous/next result |
| `s` | Stop playback |
| `r` | Cycle repeat: off, all results, one track |
| `h` / `l`, left/right | Seek backward/forward 10 seconds |
| `-` / `+` | Decrease/increase volume |
| `?` | Toggle expanded help |
| `c` | Connect Last.fm |
| `q` | Quit |

## Architecture

- `internal/ui`: Bubble Tea model, view, and commands
- `internal/youtube`: BrookTube search adapter
- `internal/player`: embedded `libmpv` playback lifecycle
- `internal/lastfm`: optional gobble-fm scrobbling and authorization

Playback uses native libmpv events and properties for progress, seeking,
volume, pause/resume, and end-of-track handling through
[`supersonic-app/go-mpv`](https://github.com/supersonic-app/go-mpv).
