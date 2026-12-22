# Nozcast: features and development notes

A more detailed document than the [README](../README.md).

A self-hosted podcast server, designed first to keep a copy of every episode, readable even without it. You listen in the browser, in any podcast app thanks to the local feeds, and in the Android app (the `android/` folder of this repository).

## Subscriptions and downloads

- You are **subscribed** to a podcast or not. Subscribing lists the episodes of the feed without downloading any; after that, the feed is checked regularly. A podcast you unsubscribe from keeps its files, which stay playable.
- Each podcast has a mode (its "Settings" page): **automatic** (new episodes are downloaded, at most N per check, 3 by default), **manual** (you pick the episodes, or "Download all") or **streaming only**. Its check interval can be set too (30 min to 24 h, or the one of the server).
- By default no audio file is ever deleted. The only exception is a rule that you choose per podcast, see "Keeping only the most recent copies" below. Replacing a cover moves the old one to `previous-covers/`.
- **Seasons and numbers**: shown (discreetly) and filterable only when the feed gives them; nothing is guessed from the titles.

## Episode groups

Some podcasts mix several shows (main show, series, specials). In the settings of a podcast, the "Groups" tab offers to sort them:

- It is an **option per podcast**, unchecked by default. Nothing changes for the other podcasts.
- The "Analyze titles" button reads the titles and **suggests** groups (name, rule, number of episodes, examples). Nothing is created until you tick it, and each group can be renamed. Run again later, the analysis only suggests what is not already in a group.
- A rule is about the title: a tag in square brackets at the start (`[NBA] …`), a name before a colon or a dash (`Podcast #12: …`), words at the start (`Open line of …`) or at the end (`… | Special`). Case and accents are ignored. An episode is in a single group, the first whose rule matches; the episodes of new checks are sorted into it automatically.
- Each group follows the mode of its podcast or has its own (automatic, manual, streaming only): this is what makes it possible to download only some groups. "Download this group" requests the episodes of a group, and a streaming group has no download button.
- Deleting a group, or unchecking the option, touches neither the episodes nor the files.
- In the API: `groups_enabled` on the podcast, `group` on the episodes, `GET /podcasts/{id}/groups` and the `group_id` filter of `GET /episodes`. Groups are created in the web interface only.

## Languages

The web interface is in French and English. The messages live in `internal/i18n/fr.json` and `en.json` (one flat key → text object each, `%s` for a value, `key.one` / `key.other` for plurals); a test checks that both files have the same keys and placeholders, and that every key used by the templates, the Go code and `app.js` exists. To add a language: add its file, its name in `Supported`, and its choice in the Settings form. The URLs, the API and the names in the files on disk do not change with the language.

## The menu and the queue

On a computer, the menu on the side leads to every page. On a phone, the bar at the bottom has Home, Search, Library and Queue, and its last button opens the rest.

The **Queue** page says how many episodes are waiting and how long there is to listen to: what is left of the ones you started, and "at least" when the feed does not give the length of one of them. Drag an episode by its handle to move it, with a mouse or a finger; from the keyboard, each episode has an arrow to go up and one to go down. "Empty the queue" asks first, and touches neither the files nor your progress. A playlist is put in order the same way.

The page of an episode shows what is used every time (listen, queue, and download when there is no copy yet). The rest is behind the "…" button: mark as played, mark the older ones as played, dismiss, add to a playlist.

## Several accounts

The library (podcasts, episodes, files, groups, local feeds) is shared. Everyone has their own account, API tokens, listening position and queue. Each account also chooses the language of the web interface (**Settings → Language**: automatic, Français or English). "Automatic" follows the language of the browser, and English is used for any other language. The first account is an administrator: it manages the podcasts (adding, subscribing, settings, downloads, directory) and creates the other accounts in **Settings → Users**. A member listens, has their own queue and changes their password, but does not modify the library. Changing a password signs out everything else that uses the account, the Android app and the other API tokens included: create a new token for each of them. Disabling an account stops it from signing in without erasing anything it listened to, and the last active administrator cannot be disabled.

In the API, the token identifies the person: `GET /me` gives their name and `is_admin`. The routes reserved for administrators answer 403 to members.

## Chapters, timestamps and transcripts (Podcasting 2.0 & embedded)

When the feed of an episode announces chapters (`<podcast:chapters>`) or a transcript (`<podcast:transcript>`, as WebVTT, SRT, JSON, text or HTML), or when a downloaded MP3/MP4/M4A file contains embedded chapters (ID3v2 `CHAP` or MP4 `chpl`/`chap`), the episode page and player show them: each chapter, transcript cue and clickable timestamp in the description jumps directly to that time. **An episode that has none shows nothing.** Nozcast makes no transcript of its own: it only reads the one of the host (speech recognition would need a much more powerful machine).

The file is requested from the host when the episode is opened (the transcript, on a click on "Show the transcript"), then kept in the database: it is not requested again as long as the feed does not change its address. These addresses come from a feed and not from you: the server refuses to connect to itself or to the local network through them. In the API: `has_chapters` and `has_transcript` on the episodes, `GET /episodes/{id}/chapters` and `GET /episodes/{id}/transcript` (404 when there are none).

## Explore: the Apple Podcasts charts

The **Explore** page (reserved to the administrator, like the directory) shows the most popular podcasts of a country, by category (News, Comedy, Technology, Sports, History…), and the chart of the episodes of the moment. Each podcast is followed with a click, or shows "Subscribed" if it is already in the library; subscribing downloads nothing.

The data comes from the public Apple charts, with no account or key. They change slowly: the server asks for them at most every 6 hours (one request per chart, plus one to find the feeds), keeps them in memory, and returns the last known chart when Apple stops answering. Nothing personal goes to Apple.

**Looking and listening without subscribing:** a click on a podcast of Explore opens its **preview**: the server reads the feed, saves the podcast as a "discovery" with the list of its episodes, and opens its page. The episodes are listened to as a stream; nothing is downloaded, the feed is not checked again. A podcast in preview appears neither in the Library, nor on the home page, nor in the search, until you subscribe to it (the episodes you started or put in the queue stay in "Resume" and the queue). Subscribing makes it enter the library. A preview that is never followed stays in the database until you remove it: in Settings, "Clean up previews" removes those older than 7 days and none of whose episodes was listened to, queued or downloaded (the database and the small files of the server, never an audio file: a folder that would hold anything else stays in place). In the API: `POST /explore/preview` and the `discovery` field of the podcasts.

The countries are set with `NOZCAST_EXPLORE_COUNTRIES` (`fr` by default, `fr,us` to add the United States). In the API: `GET /explore` (overall chart or one of a `category`) and `GET /explore/episodes`.

## Feeds that disappear

**Adding a podcast by its address:** the address is the one of its RSS feed, or of a page that leads to it: the page of the podcast on Apple Podcasts, or of one of its episodes, or a page of its website that announces its feed, as browsers and podcast apps look for it (`<link rel="alternate" type="application/rss+xml">`). Of the feeds that a page announces, the first five are looked at, and the first one that has audio episodes is kept. What is saved is the address of the feed, never the one of the page. The API (`POST /podcasts` and `POST /explore/preview`) and `nozcast add` take the same addresses.

The form of "Add a podcast" first reads the feed and shows a confirmation page (cover, title, author, number of episodes, the three latest titles, the address), with "Yes, subscribe" or "Cancel". Until you confirm, the podcast is only a preview as above: nothing is followed or downloaded. Subscribing from a search result or from Explore stays one click.

**Playlists:** each account makes its own: an ordered list of episodes, with a name of 1 to 60 characters. An episode is added from the "…" button of its page, moved or removed on the playlist page, and "Add all to the queue" puts the whole list at the end of the play queue. Deleting a playlist deletes the list only, never an episode or a file; an episode that is in a playlist is never cleaned up as an abandoned preview. In the API: `GET/POST /playlists`, `GET/PATCH/DELETE /playlists/{id}`, `PUT/POST /playlists/{id}/episodes` and `DELETE /playlists/{id}/episodes/{episode_id}`.

**Keeping only the most recent copies (optional, off by default):** a podcast in automatic mode can keep only its 3, 5, 10, 20 or 50 most recent copies ("Copies kept" in its Settings, "Scheduling" tab): every new episode is downloaded, and once there are more copies than that, the oldest **audio files** are deleted (first in, first out). Only the audio goes: the episode stays in the list, with its metadata file, its cover and the snapshots of the feed, and it can be downloaded again while its host still has the file. "Only delete episodes that were already played" limits the deletion to the episodes that someone played to the end; the others stay, whatever their age.

Several guards, because this is the only thing that deletes audio:
- the server must allow it: `NOZCAST_AUTO_DELETE=true` (false by default; without it the rule is only recorded, nothing is deleted, and `GET /status` says `auto_delete: false`);
- choosing a rule that would delete files shows how many files and how many bytes first, and asks for confirmation (in the API: `409`, then `confirm_deletion: true`);
- never an episode that is in anyone's queue or in a playlist, that someone started and did not finish, or whose copy is less than 7 days old;
- never a podcast you are not subscribed to, or in manual or streaming mode (leaving the automatic mode clears the rule), or whose feed has been failing: the copies may be all that is left;
- never if the downloads disk is not the right one (the marker file is checked first);
- each deletion is logged ("audio removed", with the podcast, the episode and the size), at most once an hour.

**Two lists of new episodes on the home page:** "Downloaded" (what the server already has, the default) and "All my subscriptions" (the recent episodes you have not played, from the podcasts you follow, downloaded or not: the others are streamed). The choice is kept in a cookie of the browser for the next visits.

Keeping a copy also means knowing when the source stops. When the feed of a podcast you are subscribed to has been failing for several days without a single successful check (3 days by default, `NOZCAST_FEED_ALERT_DAYS`), the home page shows a banner, reserved to the administrator: "its feed no longer exists" (the server answers 404 or 410) or "no longer answers" (any other failure). The copies already downloaded stay on the server. The `failing_since` field of the podcasts, in the API, gives the date of the first failure.

If you set `NOZCAST_NOTIFY_URL`, the server also sends a sentence (in English) as a `POST` (plain text) to that address, once per outage: it is the format of [ntfy](https://ntfy.sh), but any address that receives the text will do. The address is a secret (a public ntfy topic can be guessed): it goes neither in the logs nor in the error messages, and stays in `deploy/.env`. If sending fails, it is retried a little later. A successful check resets everything, and a new outage is announced again.

## The player of the Android app

- **A progress bar in the shape of the sound:** the calm and the lively passages of an episode, its jingles and its silences can be seen at a glance, and dots mark the chapters. This is for the episodes downloaded on the server as MP3 files, with server 0.15.0 or later; the others keep the plain bar. The shape stays on the phone once it has been seen, and comes along with an episode downloaded on the phone: it is there offline too.
- **A background that follows the voice:** the color behind the cover swells by 3% at most as people speak, just as much when the recording is quiet. Nothing is measured unless the player is open and plays, with the phone upright. It rests when the animations of Android are off or when the phone saves its battery.

Each has its switch in *Settings → Appearance*.

## The Android app, outside its own screens

- **Notifications of new episodes:** off until you choose, on the home page or in *Settings → Notifications*, between your favourites and all your subscriptions. The menu of a podcast can set it apart (*Always* or *Never*, on this phone only). A single notification gathers everything, and fills up without a sound while it is displayed. Only what comes out after your choice is announced, never an episode played, started, skipped, queued or put in a playlist; those also leave the notification at the next check. The app asks the server every 3 hours at most and never during the quiet hours (22:00 to 08:00 at first), or once a day at the time you choose; Android may delay a check to save the battery. An episode alone can be played or queued from its notification, without opening the app. No Google service is involved, and nothing runs when no notification is expected.
- **Shortcuts:** a long press on the icon offers *Resume listening*, *Queue*, *Inbox* and *Search*.
- **Quick settings tile:** it plays and pauses without opening the app, and shows the title (from Android 10). Add it with the pencil of the quick settings; a long press on it opens the app. When the app is closed and the phone is locked, Android asks to unlock it before the sound starts; a pause works right away.
- **Sharing a page to Nozcast:** from a browser or another app, share the page of a podcast on Apple Podcasts, its website or its feed. *Search* opens with the address, and the podcast is added when you press *Add*, never before. A member, who cannot add podcasts, can send the address to an administrator instead. A text without an address is searched.
- **Voice**, on the phone and in Android Auto: the name of a podcast plays its episode in progress, or else its newest one not played yet; the title of an episode plays this episode. Without a name, the last episode resumes. When nothing has that name, nothing plays: another episode would be worse. The server answers first, then what the phone knows, its own copies before the rest.

## Starting in development

```bash
make dev
```

The first run creates `.env` from `.env.example`. The interface is at the address `NOZCAST_PUBLIC_URL` (`http://localhost:8080`). The first visit, from the local network, offers to create the account. If the password is forgotten:

```bash
make run ARGS="password"
```

| Command | Effect |
| --- | --- |
| `make dev` | starts the server |
| `make check` | formatting, `go vet` and tests |
| `make screens` | opens every page in Chrome or Chromium, at the size of a phone and of a computer, and fails when something is out of the screen; `SCREENS_DIR=folder` keeps the pictures |
| `make build VERSION=0.1.0` | builds `bin/nozcast` |
| `make run ARGS="help"` | lists the commands of Nozcast |
| `make hooks` | enables the Git guard (once per copy of the repository) |
| `make scan` | looks for secrets and personal data in all the tracked files |

## Git guard

The repository holds the server (at the root) and the Android app (`android/`). A `pre-commit` hook (`.githooks/`) refuses any commit that contains a secret (token, key, signing password), a real email address, a file that has no business in Git (`.env`, keystore, database, audio, `CLAUDE.md`…) or a file larger than 5 MB. The values found are never shown.

To do once in each copy of the repository (on Windows, where `make` does not exist, use the `git` command):

```bash
make hooks
```

```bash
git config core.hooksPath .githooks
```

The personal words to block (domain, first name, paths…) are not in the repository: everyone puts them in `.git/forbidden-terms`, one word per line, case ignored. `make hooks-test` checks the hook; GitHub Actions replays the tests and the scan on each push (`.github/workflows/`).

## Code layout

| Folder | Role |
| --- | --- |
| `cmd/nozcast` | entry point and commands |
| `internal/config` | `NOZCAST_…` variables |
| `internal/store` | SQLite, migrations, queries |
| `internal/feeds` | fetching and reading feeds, OPML |
| `internal/downloads` | layout on disk, metadata, reading the files |
| `internal/downloader` | download queue |
| `internal/scheduler` | periodic feed checks, previews, announcing failing feeds |
| `internal/notify` | sending a sentence to the notification address (ntfy or other) |
| `internal/backup` | daily backup of the database, with rotation |
| `internal/library` | what the API and the web share; rebuilding and checking the downloaded files |
| `internal/directory` | searching for new podcasts across Apple Podcasts, fyyd and optional Podcast Index; the feed behind a page of Apple Podcasts |
| `internal/extras` | reading Podcasting 2.0 chapters/transcripts and embedded MP3/MP4 chapters |
| `internal/waveform` | the shape of the sound of an MP3, read from the headers of its frames |
| `internal/relay` | streaming: relays the audio of an episode not yet downloaded |
| `internal/localrss` | local RSS feeds |
| `internal/server` | HTTP router, CSRF protection, `/healthz` and graceful shutdown |
| `internal/api` | REST API, described in `openapi.yaml` |
| `internal/web` | web interface: listening, statistics, system health, QR login and management |
| `internal/i18n` | the messages of the interface in French and English (`fr.json`, `en.json`) |
| `internal/auth` | accounts, sessions, API tokens |
| `internal/absimport` | Audiobookshelf import |

Going to production, backup and restore: [operations.md](operations.md).
