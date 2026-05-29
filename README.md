# Setlist.fm CLI

**Every Setlist.fm endpoint, plus offline analytics no API call can return — tour shape, song frequency, what's overdue, setlist prediction.**

Setlist.fm rate-limits to 2 requests per second and 1,440 per day, which makes any real analytics workflow impossible against the live API. This CLI syncs an artist's full setlist history to a local SQLite store once, then runs every query — predict, overdue, tour shape, song gap, covers, attended stats — instantly and offline.

## Install

Requires Go 1.23+:

```bash
go install github.com/davemorin/setlist-fm/cmd/setlist-fm-pp-cli@latest
```

## Authentication

Get a free API key at https://www.setlist.fm/settings/api.

```bash
export SETLISTFM_API_KEY=your-key

# Or persist it:
setlist-fm-pp-cli auth set-token $SETLISTFM_API_KEY
```

The CLI also accepts `SETLIST_FM_API_KEY` for compatibility with existing tooling.

## Quick Start

```bash
# Sync an artist's setlist history into the local store
setlist-fm-pp-cli sync artist 'Chris Stapleton'

# Predict tonight's setlist
setlist-fm-pp-cli predict 'Chris Stapleton' --last 20 --songs 22

# What songs are most overdue for a comeback?
setlist-fm-pp-cli overdue 'Chris Stapleton' --top 10

# What covers do they play?
setlist-fm-pp-cli covers 'Chris Stapleton' --top 10

# Generate a Spotify playlist from the last show
setlist-fm-pp-cli playlist 'Chris Stapleton' --spotify
```

## Unique Features

These capabilities aren't available in any other tool for this API.

### Predictive Analytics
- **`predict`** — Generate a likely setlist using recency-weighted per-song probability
- **`song-stats`** — Total plays, first/last date, longest gap, average set position, play percentage
- **`overdue`** — Rank songs by shows-since-last-played to surface what's most due to return
- **`song-gap`** — Biggest dry spells for one song and when the comeback happened

### Tour Analytics
- **`tour-shape`** — Median set length, encore frequency, top openers and closers for one tour
- **`compare`** — Overlap, dropped songs, debuts, and set-position shifts between two tours
- **`encore`** — Top encore openers, closers, and encore frequency
- **`venue-loyalty`** — Top venues by frequency, home venue detection
- **`tour-route`** — Chronological route of a tour: dates, cities, venues

### Discovery
- **`covers`** — All cover songs played live, ranked by frequency with the original artist
- **`setlist-diff`** — Side-by-side song diff of two setlists
- **`debut`** — Songs played exactly once live

### Collector Tools
- **`attended-stats`** — Total shows, unique artists/songs/venues/cities, biggest streak, longest gap
- **`bingo`** — Printable bingo card of most-likely songs for an upcoming show
- **`since`** — Setlist updates since a given timestamp
- **`playlist`** — Export setlist as CSV, M3U, Spotify search URIs, or create a Spotify playlist directly

## Spotify Integration

Create a Spotify playlist named after the venue from any artist's last show:

```bash
# One-time setup: connect your Spotify account
setlist-fm-pp-cli auth set-spotify --client-id <your-spotify-client-id>

# Create a playlist from the last full show
setlist-fm-pp-cli playlist 'Ella Langley' --spotify

# Make it public
setlist-fm-pp-cli playlist 'Ella Langley' --spotify --spotify-public
```

Get a Spotify Client ID at [developer.spotify.com/dashboard](https://developer.spotify.com/dashboard). Set the redirect URI to `https://localhost:8888/callback`.

## All Commands

### Artists & Setlists

| Command | Description |
| --- | --- |
| `artist resolve <name>` | Resolve an artist name to a MusicBrainz MBID |
| `artist get <name-or-mbid>` | Get artist details |
| `artist setlists <name-or-mbid>` | List setlists for an artist |
| `setlist get <id>` | Get a specific setlist by ID |
| `setlist-diff <idA> <idB>` | Side-by-side diff of two setlists |

### Search

| Command | Description |
| --- | --- |
| `search artists --name <name>` | Search for artists |
| `search venues --name <name>` | Search for venues |
| `search cities --name <name>` | Search for cities |
| `search countries` | List all supported countries |
| `search setlists --artist <name>` | Search for setlists |

### Analytics (offline, from local store)

| Command | Description |
| --- | --- |
| `predict <artist>` | Predicted setlist using recency-weighted probability |
| `song-stats <artist> <song>` | Total plays, first/last date, gap, position, frequency |
| `overdue <artist>` | Rank songs by shows since last played |
| `song-gap <artist> <song>` | Biggest gaps between plays of one song |
| `tour-shape <artist>` | Set lengths, encores, openers, closers for one tour |
| `compare <artist>` | Compare two tours: overlap, dropped, added, shifts |
| `encore <artist>` | Top encore songs and encore frequency |
| `covers <artist>` | Cover songs played live, ranked by frequency |
| `debut <artist>` | Songs played exactly once live |
| `venue-loyalty <artist>` | Top venues by frequency, home venue detection |
| `tour-route <artist>` | Chronological route of a tour |
| `bingo <artist>` | Bingo card of most-likely songs |
| `playlist <artist>` | Export setlist as CSV, M3U, Spotify search, or Spotify playlist |
| `since <timestamp>` | Setlists updated since a given timestamp |
| `attended-stats <userId>` | Collector dashboard: shows, artists, songs, venues, streaks |

### Sync & Utilities

| Command | Description |
| --- | --- |
| `sync artist <name-or-mbid>` | Sync all setlists for an artist into local store |
| `sync user <userId>` | Sync a user's attended setlists |
| `doctor` | Check CLI health: config, auth, connectivity |
| `auth set-token <key>` | Save a setlist.fm API key |
| `auth set-spotify` | Connect your Spotify account |
| `which <capability>` | Find the command that does what you need |

## Output Formats

```bash
# Human-readable table (default)
setlist-fm-pp-cli covers 'Chris Stapleton' --top 10

# JSON for scripting
setlist-fm-pp-cli predict 'Radiohead' --json

# Filter to specific fields
setlist-fm-pp-cli artist get 'Radiohead' --json --select mbid,name

# CSV
setlist-fm-pp-cli overdue 'Radiohead' --csv

# Agent mode (JSON + compact + no prompts)
setlist-fm-pp-cli predict 'Radiohead' --agent
```

## Agent / MCP Usage

Add `--agent` to any command for JSON output, no prompts, and minimal token usage.

The MCP server binary exposes all commands as tools:

```bash
go install github.com/davemorin/setlist-fm/cmd/setlist-fm-pp-mcp@latest
```

Register with Claude Code:

```bash
claude mcp add setlist-fm setlist-fm-pp-mcp -e SETLISTFM_API_KEY=<your-key>
```

Exit codes: `0` success, `2` usage error, `3` not found, `4` auth error, `5` API error, `7` rate limited, `10` config error.

## Cookbook

```bash
# Sync and predict in one shot
setlist-fm-pp-cli sync artist 'Radiohead' --max-pages 10 && \
  setlist-fm-pp-cli predict 'Radiohead' --last 20 --songs 22

# Compare two tours
setlist-fm-pp-cli compare 'Phoenix' --tour 'Ti Amo Tour' --tour 'Alpha Zulu Tour'

# Generate a bingo card for tonight
setlist-fm-pp-cli bingo 'Phish' --songs 25

# Export last show as a playlist
setlist-fm-pp-cli playlist 'Radiohead' --last 1 --output spotify-search

# Daily digest
setlist-fm-pp-cli since 2026-05-01T00:00:00Z --artist 'Radiohead' --agent

# How did two shows differ?
setlist-fm-pp-cli setlist-diff 53e3ab04 7be1aaa0
```

## Health Check

```bash
setlist-fm-pp-cli doctor
```

## Configuration

Config file: `~/.config/setlist-fm-pp-cli/config.toml`

| Env Var | Required | Description |
| --- | --- | --- |
| `SETLISTFM_API_KEY` | Yes | API key from setlist.fm |
| `SETLIST_FM_API_KEY` | No | Fallback API key |
| `SETLIST_FM_BASE_URL` | No | Override API base URL |

## License

Apache-2.0
