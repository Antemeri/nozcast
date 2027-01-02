# Changelog

All notable changes to Nozcast are documented in this file.

The server and the Android app are versioned independently in this repository (`server-v*` and `android-v*` tags).

---

## Server

### [Unreleased]

#### Before updating
- **The version check and the anonymous statistics are now one box**, on by default, in Settings > Updates and anonymous statistics. If you had turned the statistics off, all of it stays off: nothing is sent, and you no longer hear about new versions until you tick the box again.

#### Added
- The page that creates the first account has this box too.
- "See what is sent", under the box, shows the next message exactly as it goes out. [What each part says](docs/operations.md#version-check-and-anonymous-statistics).
- A small notice at the bottom of the menu when a new version is out, for the administrators. On a phone, the Menu button gets a dot. The cross hides it until the next version.

#### Changed
- In French, the interface says "vous" instead of "tu".
- The daily message goes to a small service whose code is in `collector/`, instead of downloads on GitHub. It carries the version and how the server is used, as before, and now whether it is the first message of the server, of the week or of the month, and for 12 weeks the week of the installation. It has no identifier.
- The message goes out once per calendar day, after a restart too. It was every 25 hours, so a day was missed now and then.

#### Fixed
- On the page of an episode, the fields to add a bookmark no longer overlap.

---

### [server-v0.17.0] — 2026-12-31

#### Before updating
- **The "Copies kept" rules now apply without `NOZCAST_AUTO_DELETE`.** If you chose such a rule for a podcast while this variable was off, its oldest audio files are deleted once the server is updated. To keep them, choose "Keep everything" in the settings of the podcast first.
- `NOZCAST_AUTO_DELETE` no longer exists: remove it from your `.env`.
- The database does not change, and 0.16.2 can be put back without a backup. Audio files deleted in the meantime do not come back.

#### Changed
- Limiting the copies of a podcast only takes its setting: no variable on the server, no page to confirm. The oldest audio files go within a day instead of a week, also when the feed no longer answers.
- "Only delete episodes that were already played" says that an episode marked as played counts too.
- In the API, `confirm_deletion` is not needed any more and `auto_delete` is always true.
- In the API, `feed_url` is empty for a member: the address of a feed may hold the key of a paid subscription.

#### Fixed
- A download resumed by a host that sends less than what was left was taken for complete, and the audio file was cut short.
- The episodes of a manual or streaming group no longer take the place of the copies a podcast keeps.
- The limit on wrong passwords for an account no longer depends on the accents of the name typed.
- `rebuild` no longer lists an episode twice when its feed changed its identifier, and no longer gives a file to another episode with the same identifier.
- When the server, or what stands in front of it, answers with an error, the site says so and leaves the page there. The page could go blank, and the message was hidden until an episode was chosen.
- Copies are no longer forgotten when the downloads disk goes away while old ones are being deleted.
- A cover is refused while the downloads disk is not there.
- A backup made by hand only gets its name once it is whole, like the daily one.
- A search no longer takes the brackets of a description for a match.
- In the API, a page of episodes past the last one gives the right `total`, not 0.

---

### [server-v0.16.2] — 2026-12-31

#### Before updating
- Nothing to do: the database does not change, and 0.16.1 can be put back without a backup.

#### Fixed
- Importing an OPML file keeps the website of each podcast, when it is a web address.

---

### [server-v0.16.1] — 2026-12-29

#### Before updating
- Nothing to do: the database does not change, and 0.16.0 can be put back without a backup.

#### Fixed
- The *Favorites* list of the home page, on the site and in the app, keeps the episodes dismissed from the inbox. After *Dismiss all*, the new episodes of your favorite podcasts seemed to have stopped.

---

### [server-v0.16.0] — 2026-12-29

#### Before updating
- Nothing to do: the database does not change, and 0.15.2 can be put back without a backup.

#### Added
- Once a day, the server asks GitHub whether a new version is out, and tells the administrator in Settings.
- Anonymous usage statistics, to help improve Nozcast. They are on by default, and an administrator can turn them off in Settings.
- `NOZCAST_UPDATE_CHECK=false` turns both off.

---

### [server-v0.15.2] — 2026-12-23

#### Before updating
- Nothing to do: the database does not change, and 0.15.1 can be put back without a backup.

#### Changed
- In *Resume*, on the home page, the title opens the page of the episode. The cover still plays it.

---

### [server-v0.15.1] — 2026-12-23

#### Before updating
- Nothing to do: the database does not change, and 0.15.0 can be put back without a backup.

#### Changed
- The texts of the web interface are shorter and simpler, in French and in English.
- The Users page is now called Accounts.
- The notification of a feed in trouble no longer says that the copies stay on your server.
- `docs/translating.md` explains how to translate Nozcast into another language.

#### Fixed
- The activity log of the System page is in the language of the page, instead of codes and English sentences.
- The reason why the downloads disk cannot be reached is in the language of the page too.
- On a small phone, a long badge no longer squeezes the text of the activity log.
- The notification of a feed in trouble says "1 day" instead of "1 days".

---

### [server-v0.15.0] — 2026-12-23

#### Before updating
- Nothing to do: the database does not change, and 0.14.0 can be put back without a backup.

#### Added
- **The shape of the sound of an episode** (`GET /api/v1/episodes/{id}/waveform`), which the Android app draws as its progress bar: 240 levels, from the calmest passage to the loudest. For the MP3 files that the server keeps. It is worked out the first time an episode is opened, without decoding the sound, then kept in the data folder; nothing is computed ahead for the library.

---

### [server-v0.14.0] — 2026-12-22

#### Before updating
- Nothing to do: the database does not change, and 0.13.0 can be put back without a backup.

#### Added
- **The menu leads to every page:** the inbox, the playlists, the folders, the bookmarks, the history and the statistics had to be found from another page. On a phone, the bar at the bottom has *Home*, *Search*, *Library* and *Queue*, and its *Menu* button opens the rest.
- **A queue you can put in order:** drag the episodes with a mouse or a finger, or use their arrows from the keyboard. The page also says how long there is to listen to, and can empty the queue. Playlists are put in order the same way.
- **Add a podcast from the page you have at hand:** its page on Apple Podcasts, the one of an episode, or its website. Nozcast finds the feed. The API (`POST /podcasts`, `POST /explore/preview`) and `nozcast add` take these addresses too.
- **`make screens` opens every page in Chrome**, at the size of a small phone, of a phone and of a computer, in both languages. It fails when something is out of the screen, when the menu or the player is out of sight, when a text is squeezed or when the console reports an error. GitHub runs it on every change of the server and keeps the pictures for a week.

#### Fixed
- **The site fits in a phone:** the home page, the library, an episode, the inbox, the statistics and the bookmarks were wider than the screen, which pushed the bottom menu and the player out of sight. The home page was also a little too wide on a computer.
- **The selected tab can be told from the others** in *Search*, *Statistics* and *System*.
- **The home page announces as many episodes to sort as the inbox shows:** it counted the whole back catalogue.
- **Errors of downloads and feeds are written in the language of the page.** The API still gives them in English.
- The playback settings are saved with *Save*, no longer *Save the language*, and the welcome page no longer says that there can be only one account.
- The wave of the small player is no longer cut into dots, and the *Continue listening* row lines up with the rest of the page on a computer.
- **What is selected from the keyboard no longer hides behind the menu or the player.** A title in one long word is no longer cut without a sign.

#### Changed
- **The page of an episode is down to what is used every time:** listen, queue, and download when there is no copy. The rest is behind *…*, with one line per playlist instead of a list to open and a button.
- The buttons to the inbox, the playlists, the folders, the bookmarks and the history are no longer at the top of the library, nor the statistics in the settings: they are in the menu.
- Each version of the server has its release on GitHub again, with the notes of this file.
- **Pages, lists of the API, feeds, styles and scripts are sent compressed (gzip):** 200 episodes take 10 KB instead of 106. Audio and pictures are sent as before.

---

### [server-v0.13.0] — 2026-12-22

#### Before updating
- **Back up the database first:** the migration `0025` cannot be undone, and an older version refuses a database that went through it.

#### Security
- **A malformed MP4 file no longer stops the server:** reading the chapters of a downloaded file whose boxes announce an absurd size crashed the whole process.
- **Sign-in attempts sent together are limited like the others:** an attempt counts before its password is checked. The limit per account no longer applies to the local network, where a stranger could otherwise lock an owner out of their own home; the limit per address still does.
- **Changing a password also revokes the API tokens of the account**, as the page already said. The Android app has to be connected again afterwards.
- `GET /status` gives the reason why the downloads folder fails (it holds a path) to administrators only.
- Refused sign-ins take at most 100 of the 500 lines of the activity log: they can no longer erase the rest.

#### Fixed
- **Rebuilding the database gives each podcast back as it was followed:** `podcast.json` now holds the subscription and the download mode. Before, `nozcast rebuild` subscribed to everything, previews included. A damaged copy of a feed is skipped for the one before it.
- **Marking as played is not listening** (`0025_marked_by_hand.sql`, `marked` in the progress requests): episodes marked by hand, one by one or in a batch, no longer add hours to the statistics nor fill the history. The batches made before are recognised in the history and in the all-time total; the hours already counted in the statistics stay.
- **A playlist keeps the episodes of a preview:** they were hidden, then lost as soon as the playlist was reordered.
- **Episodes imported from another folder are found by the search** (`0025` adds the missing ones).
- **One podcast whose folder cannot be written no longer stops the download queue:** its episodes fail and are retried, the others go on.
- The integrity check stops with the server, a bookmark that is gone is not reported as a server error, and the titles in the Markdown export of the bookmarks are escaped.
- Only the last 10 backups made from the **System** page are kept.

#### Changed
- The refusal (409) of a `keep_last` rule gives `would_delete_count` and `would_delete_bytes` as numbers.
- The build image is pinned by digest.

---

### [server-v0.12.1] — 2026-12-21

#### Added
- **Configurable Inbox time window (`since_days`):** optional `since_days` query parameter on `GET /api/v1/episodes` and `POST /api/v1/episodes/inbox/dismiss-all` to focus inbox triage on recent episodes instead of full back-catalog archives. The web `/boite` page defaults to the last **3 weeks (21 days)** with quick period chips (`7d`, `14d`, `3w`, `30d`, `All`).

---

### [server-v0.12.0] — 2026-12-21

#### Added
- **Per-podcast intro & outro skip (`0022_skip_preferences.sql`):** configure per-account intro and outro skip durations (`0–600s`) per podcast (`PATCH /api/v1/podcasts/{id}/preferences`, exposed on `Podcast` and `Episode`), applied automatically in the web player and Android app.
- **Bulk episode actions & Mark older as played:** mark all older episodes of a podcast as played in one click (`POST /api/v1/podcasts/{id}/mark-older-played`) and run batch episode actions (`POST /api/v1/episodes/batch` for `mark_played`, `mark_unplayed`, `enqueue`, `dequeue`, `dismiss`, `undismiss`).
- **Inbox triage & Dismissed state (`0023_dismissed_episodes.sql`):** dedicated `/boite` triage inbox for incoming unplayed episodes not yet queued or in a playlist, with `POST/DELETE /api/v1/episodes/{id}/dismiss`, `POST /api/v1/episodes/inbox/dismiss-all` (*Dismiss all*), and `?inbox=true` / `?dismissed=true` filters. Dismissing never deletes audio files and never pollutes listening history or statistics.
- **Personal podcast folders (`0024_podcast_folders.sql`):** organize subscriptions into per-account thematic folders (`/dossiers`, `/dossiers/{id}`, full `/api/v1/folders` CRUD, `folder_ids` on `Podcast`, `?folder_id=` episode filter, and folder filter chips in the Library).
- **Searchable Bookmarks page & Obsidian Markdown export (`/signets`):** search across all timestamped bookmarks (`GET /api/v1/bookmarks?q=`) and export them as clean Markdown grouped by podcast and episode (`/signets/export.md`).

---

### [server-v0.11.0] — 2026-12-21

#### Added
- **Favorite podcasts (per account):** mark podcasts as favorites (`user_favorites`), view them at the top of the library, and filter the Home screen with the new **Favorites** tab (`/?liste=favoris`, `POST/DELETE /api/v1/podcasts/{id}/favorite`, `GET /api/v1/episodes?favorite=true`, `is_favorite` on `Podcast`).
- **Timestamped bookmarks:** save timestamped notes (up to 280 characters, strictly per account) from the episode page or directly from the full-screen web player, with full REST API CRUD (`GET /api/v1/bookmarks`, `GET/POST /api/v1/episodes/{id}/bookmarks`, `DELETE /api/v1/bookmarks/{id}`).
- **Listening history (`/historique`):** dedicated page with **In progress** and **Finished** tabs.
- **Auto-completion threshold (per account):** episodes automatically mark as played at **95%** by default, capped to the last 2 minutes so long episodes are never cut short (`0 / 90 / 95 / 98%`, configurable in Settings and via `PATCH /api/v1/me/settings`, exposed on `GET /api/v1/me`).
- **OPML 2.0 export:** export your library (original feeds or local Nozcast feeds) from Settings (`/reglages/opml`) or CLI (`nozcast export [--local] [file.opml]`).
- **`subscribed=true` filter** on `GET /api/v1/episodes`.

#### Performance
- **SQLite optimization for 12,000+ episode libraries:** added 8 targeted indexes (`0021_performance_indexes.sql`), WAL/cache PRAGMA tuning (`synchronous=NORMAL`, 16 MiB page cache, in-memory temp store), dynamic SQL predicate building in `ListEpisodeViews`, and a 15,000-episode regression test (`internal/store/perf_test.go`). On 15,000 episodes: FTS5 search dropped from ~145 ms to ~3 ms, `keep_last` pruning from ~170 ms to ~6 ms, and listening history queries from ~31 ms to ~9 ms.

---

### [server-v0.10.0] — 2026-12-21

#### Added
- **Full-text search (SQLite FTS5):** search across episode titles, descriptions, and transcripts (`0017_fts_search.sql`) with matched excerpts and direct jump to transcript timecodes.
- **Embedded audio chapters:** pure-Go extraction of ID3v2 (`CHAP`/`CTOC`) chapters from MP3 files and Nero/QuickTime (`chpl`/`tref`) chapters from MP4/M4A files, in addition to Podcasting 2.0 `<podcast:chapters>`.
- **Clickable timestamps** in episode descriptions on the web interface (`04:12`, `1:12:30`, etc.).
- **Additional podcast directories:** **fyyd** (enabled out of the box, no API key) and optional **Podcast Index** (`NOZCAST_PODCASTINDEX_KEY` / `NOZCAST_PODCASTINDEX_SECRET`) alongside Apple Podcasts.
- **Listening statistics & disk usage (`/statistiques` & `GET /api/v1/stats`):** listening sessions (`0018_stats_activity.sql`), period filters (`7d`, `30d`, `year`, `all`), streaks, top podcasts, hourly/weekday distribution, and server storage overview for admins.
- **System health & activity log (`/systeme`):** admin view for database integrity checks, on-demand backups, and filterable activity history.
- **QR code login:** pure-Go SVG QR code shown when creating an API token in Settings for one-scan pairing with the Android app.

#### Security & Reliability
- Generalized SSRF protection (`feeds.PublicTransport` blocking private, loopback, link-local, CGNAT/Tailscale, and NAT64 ranges, plus redirect scheme validation) across the streaming relay, audio/cover downloader, remote image cache, and feed scheduler.
- Strict separation between web session cookies (`AuthenticateSession`) and API Bearer tokens (`/api/v1/*`).
- Revoking all API tokens on password reset, explicit `NOZCAST_TRUSTED_PROXIES` handling for `X-Forwarded-For`, PBKDF2 concurrency limiting, and stricter proxy header checks on initial setup (`/bienvenue`).
- Hardened automatic deletion (`keep_last`) with transactional re-validation before file removal, safer `fetchPart` resume timer handling, `nozcast rebuild` respecting previously pruned episodes, bounded SQLite pool, and fixed WebVTT/SRT cue parser crash on malformed lines.
- Pinned all GitHub Actions workflows by commit SHA and enabled `go test -race` in CI.

---

### [server-v0.9.0] — 2026-12-19

#### Added
- **Per-account playlists** (`0015_playlists.sql`, web UI and `/api/v1/playlists`).
- **Feed preview before subscribing** when adding a podcast by RSS URL.
- **Two home lists** (*Downloaded* and *All subscriptions*).
- **Optional `keep_last` retention rule** per podcast (`0016_keep_last.sql`, disabled by default behind `NOZCAST_AUTO_DELETE=true`, with confirmation prompt and safeguards for queued, in-progress, playlist, and recent episodes).
- Automated multi-arch Docker image publishing (`amd64` / `arm64`) to `ghcr.io/antemeri/nozcast`.

---

### [0.8.0] — 2026-12-18 (Initial public release)

#### Added
- Core self-hosted Go podcast server with pure-Go SQLite (WAL), embedded `html/template` + htmx bilingual UI (French / English), and minimal `scratch` Docker image.
- Background feed checker (`ETag` / `Last-Modified`), resilient audio downloader (`.part` resume, SHA-256 verification, disk space guard, `.nozcast-downloads` mount marker), plain-folder storage, and `nozcast rebuild` recovery.
- Multi-account authentication (admin & member roles, PBKDF2-SHA256, 30-day sessions, API tokens), web player with queue and sleep timer, streaming relay, local RSS feeds per podcast, Podcasting 2.0 chapters & transcripts, episode groups & seasons, Explore charts with preview, dead-feed alerts (`NOZCAST_NOTIFY_URL`), daily `VACUUM INTO` backups, Audiobookshelf read-only importer, and documented OpenAPI v1 contract.

---

## Android App

### [Unreleased]

#### Changed
- In French, the app says "vous" instead of "tu".

---

### [android-v0.8.0] — 2026-12-31

#### Added
- **Chapter images** can be switched on in *Settings → Appearance*. They are now off by default, because loading them contacts the website of the podcast. The titles and the links of the chapters stay.

#### Changed
- Limiting the copies a podcast keeps no longer asks for a second confirmation. It works with server 0.16.2 and with 0.17.0.

#### Fixed
- **Two accounts on the same server no longer mix:** listens, queue, downloads and the settings of each podcast are kept apart. What is already on the phone goes to the connected account at the first launch, even offline. An audio file downloaded by both accounts stays until neither needs it.
- If you change accounts before that is done, the data of the old account stays on the phone and comes back when you reconnect with the same token. It is never given to another account.
- **New versions of the app are found again** when many versions of the server came out in between. When the check finds nothing, it says that it failed instead of saying that the app is up to date.

---

### [android-v0.7.1] — 2026-12-23

#### Changed
- The texts of the app are shorter and simpler, in French and in English.

#### Fixed
- A phone that is neither in French nor in English now gets the app in English instead of French.

---

### [android-v0.7.0] — 2026-12-23

#### Added
- **Notifications of new episodes**, for your favourites or all your subscriptions, with an exception for any podcast in its menu. A single notification gathers them and fills up without a sound; an episode you have already played, skipped or queued is not announced. The server is asked every 3 hours at most and never at night, or once a day at the time you choose. Off until you choose, and without any Google service.
- **A progress bar in the shape of the sound:** the calm and the lively passages, the jingles and the silences can be seen before you get there, with a dot for each chapter. For the episodes downloaded on the server as MP3 files; the others keep the plain bar. It needs server 0.15.0, stays on the phone for offline listening, and can be switched off in *Settings → Appearance*.
- **The background of the player follows the voice**, barely. Only while the player is open and plays: it rests when the animations of Android are off or when the phone saves its battery, and can be switched off in *Settings → Appearance*.

#### Changed
- The playback notification carries the logo of Nozcast instead of a plain moon.

---

### [android-v0.6.0] — 2026-12-22

#### Added
- **Shortcuts on the icon:** a long press resumes the last episode, or opens the queue, the inbox or the search.
- **A quick settings tile** that plays and pauses without opening the app, with the title of the episode.
- **Share a page to Nozcast** to add its podcast: a page of Apple Podcasts, the website of the podcast or its feed. Nothing is added before you press *Add*. The pages need server 0.14.0; an older server only takes feeds.
- **Voice, on the phone and in the car:** "Play The Lighthouse Hour" plays the episode in progress of this podcast, or else its newest one not played yet; the title of an episode plays this episode. When nothing has that name, nothing plays, rather than something else.
- **Search in Android Auto**, among your podcasts and their episodes. Without the server, among those the phone knows.
- **Shorter silences and boosted voices**, only for the podcasts you choose, in the panel of their speed. The cut is gentle: it leaves breaths alone and spares the words of a quieter speaker. The voices are processed by the app itself: the same result on the speaker, over Bluetooth and in the car.
- **A small step back when you resume:** 5 seconds after a pause of 5 minutes, 10 after an hour, 20 after a day. Never into a skipped intro, never away from a place you have just chosen, and it can be switched off in *Settings → Playback*.

#### Changed
- **The Library opens on your podcasts:** the shortcuts are a small grid instead of a column of rows.
- **The settings start with the playback.** The server comes first only when it needs you: none yet, out of reach, or with a problem.
- **The bottom bar blurs what passes behind it**, so that its labels no longer mix with the lists. Up to Android 12, it is darker instead.

#### Fixed
- **A place chosen right after the app is opened is no longer lost:** the progress bar, the chapters and the buttons that skip had no effect until the episode had been played.
- **Adding a podcast says what really happens:** the server lists the episodes already out, and downloads the next ones as they come. The app said that it downloaded the latest ones.
- **The tiles of the Library have icons:** they had the initials of French words in every language, such as *Tr* (*triage*) for the inbox.
- **A long value no longer cuts the words of its name** in the settings, on a narrow screen or with a large font: it goes below.

---

### [android-v0.5.0] — 2026-12-22

#### Fixed
- **Covers in Android Auto:** the lists and the player of the car had none, because Android Auto only reads covers through a content provider of the app and never sees the token of the server. The provider gives covers and nothing else.
- **A cover that failed once comes back:** the error itself was kept in the image cache, everywhere in the app.
- **Skipping the outro ends the episode like listening to it:** the next episode starts at its own position, the "end of episode" sleep timer stops the playback, and an outro longer than the last 5% of an episode is skipped as well. Pausing in the outro no longer skips it.
- **The next episode skips its intro** even when its position was read again in the meantime.
- **The copy on the phone stays until the episode is left**, instead of disappearing at 95% with the last minutes still to hear.
- **Widget:** the buttons work with the app closed, a widget added during playback shows the right state, and other apps can no longer send it commands.
- **Marking as played is not listening:** the app says so to the server, which leaves it out of the statistics and of the history (a server without this field ignores it).
- **The token saved on the phone is never sent to another server** typed in the settings, nor over http once the server was reached over https. The address field no longer starts with an example address.
- **The controls of the player stay in sight** in landscape (cover on the side) and in a small window (smaller cover).
- **Inbox:** a card comes back when the server refuses the action, and *Dismiss all* no longer lets a page asked before bring the episodes back.
- Skipping in an episode of unknown length no longer goes back to its start.
- Failures in folders, in *Dismiss* and in *Mark older as played* are said, and a refused request is no longer reported as an unreadable feed.
- The number of files a `keep_last` rule would delete comes from the server as a number, not from its sentence.

#### Changed
- Sorting many episodes reloads the catalog at most every 3 seconds instead of once per card.

---

### [android-v0.4.1] — 2026-12-21

#### Added
- **Configurable Inbox time window (default 3 weeks):** Inbox triage now focuses on the last **3 weeks (21 days)** by default instead of showing thousands of archived episodes. Configurable in *Settings → Library modules → Inbox time window* (`7 days`, `14 days`, `3 weeks`, `30 days`, `90 days`, `All episodes`) and directly from a chip in the Inbox header.

#### Fixed
- **Seamless paused cover art morphing:** expanding or collapsing the full-screen player while paused now flies the shared cover art directly to/from its `88%` settled size and `72%` desaturation — eliminating the `100% → 88%` shrink snap on open.
- **Inbox pagination & error feedback:** fixed pagination offset when swiping through large decks so cards never skip or silently loop when an action fails.

---

### [android-v0.4.0] — 2026-12-21

#### Added
- **Tinder-style Inbox triage (`InboxScreen`):** stacked swipeable episode cards (swipe right to keep, swipe left to pass, plus quick Dismiss / Play / Keep buttons), toggleable Cards / List view, **Dismiss all** confirmation action, and a configurable **Keep destination** (Play queue or any personal playlist, with one-tap creation of a dedicated *Listen later* playlist).
- **Personal podcast folders (`FoldersScreen` & `FolderDetailScreen`):** create, rename, and delete folders, assign podcasts from the podcast menu, filter the Library with folder chips, and browse each folder's dedicated episode feed.
- **Centralized Bookmarks screen (`BookmarksScreen`):** full-text search across all timestamped notes, one-tap jump to the exact timestamp, and Markdown export via the Android share sheet (Obsidian-ready).
- **Per-podcast intro & outro skip:** configurable from the podcast options menu and applied automatically in ExoPlayer (`PlaybackService` & `ProgressRecorder`), plus **Mark older episodes as played** and **Dismiss / Restore** in the episode sheet.
- **Toggleable Library modules:** enable or disable *Inbox*, *Folders*, *Bookmarks*, *Playlists*, and *History* individually in *Settings → Library modules* to hide unused features across the app.
- **Playback speed bottom sheet (`SpeedSheet`):** precision `0.5×–3.0×` slider in `0.1×` increments, `−` / `+` stepper buttons, quick presets (`0.8×`, `1×`, `1.2×`, `1.5×`, `1.8×`, `2×`), and one-tap reset to `1×` (saved per podcast).

#### Improved
- **Sleek player scrubber & mini-player bar:** replaced the wavy indicator with a crisp Apple Music / Spotify-inspired straight pill scrubber featuring chapter markers, tactile expansion and glow while dragging, a floating live timestamp + chapter preview pill, and haptic ticks on chapter boundaries.
- **Continuous morphing player transition (`MorphingPlayerOverlay`):** opening, closing, or dragging down the full-screen player morphs smoothly in real time into the mini-player pill with a shared flying cover art, subtle background depth scaling, and rising bottom navigation bar.
- **Living cover art & expressive controls:** cover artwork gently settles (`88%` scale with light desaturation) when paused and pops to full vibrancy (`100%` with tinted elevation) on play; Play/Pause morphs between circle and rounded squircle, and `−10s` / `+30s` buttons kick-rotate with crisp haptics.

---

### [android-v0.3.1] — 2026-12-21

#### Improved
- **Sticky Home feed header:** the *Latest episodes* header and filter chips stay pinned at the top while scrolling the Home screen.
- **Translucent bottom bar fade:** softened the bottom navigation fade and removed resting opaque row backgrounds so artwork and titles glide softly behind the bottom bar.
- **Safer episode swipe gestures:** added strict horizontal angle locking (`|dx| >= 2 * |dy|`, 18 dp lock slop), raised the arming threshold to `104 dp`, and added an **Undo** button to queue/played snackbars (restoring exact previous listening position and queue membership).

---

### [android-v0.3.0] — 2026-12-21

#### Added
- **Chronological Home episode feed:** replaced the home new-episode pebbles with a clean vertical paginated feed with **Favourites**, **Downloaded**, and **Subscribed** filter chips, swipe actions, and direct playback.
- **Favourite podcasts:** star toggle on podcast pages (for all accounts), dedicated *Favourites* section in Library, and priority placement on Home tiles.
- **Timestamped bookmarks:** quick bookmark button with note dialog in the full-screen player, plus a Bookmarks section on episode pages (add, jump to timestamp, delete).
- **Listening History screen:** **In progress** and **Finished** tabs accessible from Home and Library.
- **Auto-complete threshold:** synced per-account setting in *Settings → Playback* (`Disabled / 90% / 95% / 98%`) and applied live in `ProgressRecorder`.

---

### [android-v0.2.0] — 2026-12-21

#### Added
- **Playlists** management (create, rename, delete, reorder, play all, add from episode menu).
- **Explore charts** with country/category filters and episode/podcast preview before subscribing, plus **directory source picker** (Apple Podcasts, fyyd, Podcast Index).
- **Listening statistics** screen in Settings (`7d`, `30d`, `year`, `all`).
- **Clickable timestamps** in episode descriptions, **chapters** in the full-screen player (with thumbnails and links), **season filter**, in-podcast search, and episode **Share** button.
- **Swipe gestures** on episode rows (queue / mark played) with smooth rubber-band damping and single haptic tick.
- **Android Auto** (`MediaLibraryService`), **home screen player widget**, **QR code login** (`zxing-android-embedded`, no Google Play Services), per-podcast `keep_last` settings with HTTP 409 confirmation, bilingual FR/EN parity test, Fastlane metadata, and signed GitHub Releases compatible with **Obtainium**.

#### Fixed
- Reloaded account role and username when changing the API token on the same server.
- Excluded Room database from Android Auto Backup to prevent ghost downloads on device restore.
- Cleaned up `PlayerViewModel` and `PlaybackService` listener/coroutine lifecycles and hardened Keystore error handling in `TokenCipher`.

---

### [android-v0.1.0] — 2026-12-19

#### Added
- Initial public Android release (Kotlin & Jetpack Compose, `io.github.antemeri.nozcast`, French & English).
- Encrypted API token storage (Android Keystore AES-GCM), offline downloads via WorkManager, Media3 background playback service, synced progress & queue, sleep timer (shake to extend, fade-out, auto-schedule), predictive back navigation, cover color tinting, and episode chapters & transcripts.
