# ytmx

A keyboard-driven YouTube Music terminal client built with
[Bubble Tea](https://github.com/charmbracelet/bubbletea).

The initial version searches YouTube through `yt-dlp` and plays audio with
`mpv`. It does not log in to YouTube Music or modify your account/library.

## Requirements

- Go 1.24+
- `yt-dlp`
- `mpv`

YouTube changes frequently. If searches work but playback reports format or
signature extraction errors, update `yt-dlp` to a current release rather than
using an older distribution package.

## Run

```sh
make run
```

## Keys

| Key | Action |
| --- | --- |
| `/` | Focus search |
| `enter` | Search or play selected result |
| `j` / `k`, arrows | Move selection |
| `space` | Pause/resume |
| `h` / `l`, left/right | Seek backward/forward 10 seconds |
| `-` / `+` | Decrease/increase volume |
| `n` | Play next result |
| `q` | Quit |

## Architecture

- `internal/ui`: Bubble Tea model, view, and commands
- `internal/youtube`: `yt-dlp` search adapter
- `internal/player`: `mpv` process lifecycle

Playback uses mpv's JSON IPC protocol for progress, seeking, volume, and
pause/resume controls. mpv playback errors are shown directly in the TUI.
