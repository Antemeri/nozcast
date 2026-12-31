<p align="center">
  <img src="internal/web/static/logo.svg" alt="" width="88">
</p>

<h1 align="center">Nozcast</h1>

<p align="center">
  <strong>A self-hosted podcast server, with an Android app.</strong><br>
  Nozcast keeps a copy of your podcasts on your own disk.
</p>

<p align="center">
  <a href="https://github.com/Antemeri/nozcast/actions/workflows/server.yml"><img alt="CI" src="https://github.com/Antemeri/nozcast/actions/workflows/server.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-A9BC8E.svg"></a>
  <img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-E58B64.svg">
</p>

<p align="center">
  <img src="docs/screenshots/home.png" alt="The Nozcast home page: the menu, podcasts, episodes to resume, new episodes and the player" width="100%">
</p>

## What it does

Nozcast subscribes to the RSS feeds of the podcasts you follow, downloads their episodes to your own disk, and lets you listen to them from a browser or an Android app. If a podcast disappears, or its host goes away, your copy is still there, in plain folders you can read without the server.

## Features

- Add a podcast by its RSS address, its Apple Podcasts page or its website, or import and export an OPML file.
- Episodes download in the background, with a queue, resume and retries. Each podcast can be automatic, manual or streaming only.
- Your copies are plain files sorted by podcast and year, with a dated snapshot of every feed. The database can be rebuilt from the disk.
- Nothing is deleted unless you turn on the "keep the N most recent" rule for a podcast. It is off by default and asks for confirmation.
- The web player streams episodes or plays your downloads. It resumes where you stopped and has a sleep timer, a queue and playlists you reorder by dragging.
- Speed and intro/outro skip are set per podcast, and you choose when an episode counts as played.
- It also has a listening history, an inbox to sort new episodes, and folders.
- Bookmarks are timestamped. You can search them and export them to Markdown.
- Chapters (Podcasting 2.0 and embedded MP3/MP4), transcripts, and timestamps you can click in descriptions.
- There is an [Android app](#android-app).
- Several people can share a server, as admins or members. Each has their own progress, favorites, folders, inbox, bookmarks, queue, playlists and statistics.
- Search covers titles, descriptions and transcripts (SQLite FTS5). To find new podcasts, search Apple Podcasts, fyyd and optionally Podcast Index, or browse the charts and preview a podcast before subscribing.
- When a feed stops responding you get a warning, and a notification if you set one up. Admins have a page for system health and activity.
- You can copy an Audiobookshelf podcast library instead of starting over.
- The REST API is described in an [OpenAPI file](internal/api/openapi.yaml).
- It runs as one static binary with SQLite, in a minimal Docker image, and backs up its database every day.

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/podcast.png" alt="A podcast page with its episodes"></td>
    <td width="50%"><img src="docs/screenshots/player.png" alt="The full-screen player with the episodes that come next"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/library.png" alt="The library: folders, favorites and all the podcasts"></td>
    <td><img src="docs/screenshots/queue.png" alt="The queue, with the total listening time"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/downloads.png" alt="The downloads page"></td>
    <td align="center"><img src="docs/screenshots/mobile.png" alt="The home page on a phone" width="48%"></td>
  </tr>
</table>

The podcasts in these screenshots are made up.

## Quick start

Nozcast runs in Docker behind the reverse proxy of your choice.

**1. With the published image (recommended).** Each [release](https://github.com/Antemeri/nozcast/releases) comes with a Docker image for amd64 and arm64 (`ghcr.io/antemeri/nozcast:0.16.2`, or `latest`). You only need the compose file and the settings, no source and no build:

```bash
mkdir nozcast && cd nozcast
curl -fsSLO https://raw.githubusercontent.com/Antemeri/nozcast/main/deploy/docker-compose.yml
curl -fsSL https://raw.githubusercontent.com/Antemeri/nozcast/main/deploy/.env.example -o .env
# edit .env: version, public URL, and the two folders below
docker compose pull && docker compose up -d --no-build
```

**2. By building it yourself.** If you prefer to build from the source (or want a version that is not released yet):

```bash
git clone https://github.com/Antemeri/nozcast.git
cd nozcast/deploy
cp .env.example .env        # then edit it, and comment the NOZCAST_IMAGE line
docker compose up -d --build
```

In the `.env` file (`deploy/.env` if you build), `NOZCAST_DATA` is a folder on a **local disk** (it holds the SQLite database, never put it on a network share) and `NOZCAST_DOWNLOADS` is where the episodes go. Both must exist, and be writable by `NOZCAST_USER`. The first time, create the admin account with `docker compose exec nozcast /nozcast password alice` (or open the server directly from your local network without a reverse proxy).

Health check: `/healthz`. Backups, restore and updates are covered in the [operations guide](docs/operations.md). Release history is in [`CHANGELOG.md`](CHANGELOG.md).

### Settings

Settings are environment variables. In Docker, the ones listed in [`deploy/docker-compose.yml`](deploy/docker-compose.yml) can be set in `deploy/.env`.

| Variable | Default | |
| --- | --- | --- |
| `NOZCAST_PUBLIC_URL` | required | Public address of the server, without a trailing slash |
| `NOZCAST_DATA_DIR` | required | Folder of the SQLite database (local disk) |
| `NOZCAST_DOWNLOADS_DIR` | required | Folder of the downloaded episodes (must exist) |
| `NOZCAST_ADDR` | `:8080` | Listen address |
| `NOZCAST_REFRESH_INTERVAL` | `1h` | How often feeds are checked (5 minutes at least) |
| `NOZCAST_MIN_FREE_GB` | `10` | Downloads pause below this much free space |
| `NOZCAST_BACKUP_KEEP` | `7` | Daily database backups kept, `0` turns them off |
| `NOZCAST_EXPLORE_COUNTRIES` | `fr` | Countries of the charts on the Explore page, comma separated |
| `NOZCAST_FEED_ALERT_DAYS` | `3` | Days a feed must fail before it is reported |
| `NOZCAST_AUTO_DELETE` | `false` | `true` lets the podcasts that ask for it keep only their N most recent copies (deletes the oldest audio files, never anything else) |
| `NOZCAST_UPDATE_CHECK` | `true` | Once a day, asks GitHub whether a new version is out, and sends the anonymous statistics. `false` turns both off |
| `NOZCAST_NOTIFY_URL` | none | Address that receives a plain-text message when a feed is lost (ntfy, for instance). It is a secret |
| `NOZCAST_PODCASTINDEX_KEY` / `NOZCAST_PODCASTINDEX_SECRET` | none | Optional API credentials to enable Podcast Index alongside Apple Podcasts and fyyd (secrets) |
| `NOZCAST_TRUSTED_PROXIES` | none | Comma-separated proxy IPs or CIDRs trusted for `X-Forwarded-For` (e.g. `127.0.0.1,172.16.0.0/12`) |
| `NOZCAST_LOG_FORMAT` / `NOZCAST_LOG_LEVEL` | `json` / `info` | |
| `TZ` | `Europe/Paris` | Time zone used in Docker for backup dates and episode file dates |

## How files are stored

Downloads stay readable without Nozcast. If you lose the database, it can be rebuilt from the disk.

```
downloads/
└── l-heure-du-phare/
    ├── podcast.json                 # podcast metadata
    ├── cover.jpg
    ├── feed-snapshots/              # dated copies of the original feed
    └── 2026/
        ├── 2026-12-17 - La tempête de jeudi.mp3
        └── 2026-12-17 - La tempête de jeudi.json   # episode metadata
```

## Build from source

You need Go 1.27 or newer. There is no C dependency.

```bash
make dev                      # first run creates .env from .env.example, then starts the server on :8080
make check                    # gofmt, go vet and the tests
make screens                  # opens every page in Chrome, at the size of a phone and of a computer
make build VERSION=0.1.0      # static binary in bin/nozcast
```

Built with Go and its standard library, SQLite (pure Go, no CGO), `html/template` and [htmx](https://htmx.org). The web interface is embedded in the binary. The code is split into small packages under `internal/`, one per job (feeds, downloads, scheduler, store, API, web…).

## Android app

The Android app (Kotlin and Jetpack Compose) is in [`android/`](android/). It talks to the server through the REST API. A signed APK is attached to each Android [release](https://github.com/Antemeri/nozcast/releases) (`android-v*`, compatible with [Obtainium](https://github.com/ImranR98/Obtainium)): download it, allow installation, then scan the QR code from **Settings → API tokens** on your server (or enter the address and token manually).

- Latest episodes by date, an inbox you swipe through, folders, favorites, listening history and statistics.
- Progress and queue synced with the server.
- A progress bar in the shape of the sound. Speed, shorter silences and boosted voices per podcast.
- Chapters, timestamps, playlists, and bookmarks with Markdown export for Obsidian.
- Explore charts with preview, swipe gestures and grouped notifications of new episodes.
- Home screen widget, quick settings tile, icon shortcuts, and Android Auto with voice and search.
- Share the page of a podcast to the app to add it.
- You can hide the library sections you don't use.

<table>
  <tr>
    <td width="25%"><img src="docs/screenshots/android-home.png" alt="Android home screen with favorites, continue listening and latest episodes feed"></td>
    <td width="25%"><img src="docs/screenshots/android-player.png" alt="Android full-screen player with chapters, progress bar, bookmarks and queue"></td>
    <td width="25%"><img src="docs/screenshots/android-podcast.png" alt="Android podcast page with favorite star, filters and episode groups"></td>
    <td width="25%"><img src="docs/screenshots/android-episode.png" alt="Android episode page with the place to resume at, chapters, timestamped bookmarks and description"></td>
  </tr>
</table>

## How it's made

Nozcast is vibe-coded: written almost entirely by Claude, directed by a sysadmin who isn't a developer. It has a real test suite and documented design choices, but no experienced developer has reviewed it line by line. Keep backups, read the code before exposing it to the internet, and feel free to open an issue or a pull request.

## Status

Nozcast is young. It works, but expect rough edges.

- The web interface is in French and English (it follows the language of your browser, and each account can pick one in Settings). The Android app is in French and English too, and follows the language of the phone. Any other language gets English.
- Search and charts call Apple's public APIs, fyyd, and optionally Podcast Index (when configured). Nothing else leaves your server except requests to the podcast hosts, the notification address if you set one, and the two below.
- **New versions:** once a day, the server asks GitHub for the number of the latest version.
- **Anonymous statistics:** once a day, the server shares anonymous usage statistics that help improve Nozcast. No personal data is collected, and an administrator can turn them off in Settings. [What is counted](docs/operations.md#anonymous-statistics).
- It is meant to sit behind a reverse proxy that provides HTTPS.
- Syncing progress with other podcast apps (gPodder) is not done.

## Contributing

Issues and pull requests are welcome. Run `make check` before sending a change, and `make hooks` once per clone: it enables a pre-commit check that blocks secrets and personal information. More notes for contributors (features in detail, code layout, the Git guard) are in [`docs/features.md`](docs/features.md).

To translate Nozcast into another language, see [`docs/translating.md`](docs/translating.md).

## License

[MIT](LICENSE). The bundled Figtree font and htmx keep their own licenses, in [`internal/web/static/`](internal/web/static/).
