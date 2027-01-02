# Operating Nozcast

Run the commands from the `deploy/` folder of the repository.

## Going to production

1. Create the folder of the database, on a **local** disk, and make sure the downloads folder exists (on a NAS, for instance):

   ```bash
   mkdir -p /opt/nozcast-data
   ```

2. Copy the configuration and fill it in. You choose `NOZCAST_DOWNLOADS` and `NOZCAST_USER`.

   ```bash
   cp .env.example .env
   ```

   `NOZCAST_USER` must be able to write in both folders. On an SMB share, the owner of the files is set by the `uid=` and `gid=` mount options: use the same values.

3. Start, with the published image (the `NOZCAST_IMAGE` line of `.env`):

   ```bash
   docker compose pull && docker compose up -d --no-build
   ```

   or, to build it from the source (comment the `NOZCAST_IMAGE` line first):

   ```bash
   docker compose up -d --build
   ```

4. Create the first account, which is an administrator. The password is shown once, change it afterwards in the settings:

   ```bash
   docker compose exec nozcast /nozcast password alice
   ```

   The other people are then created in Settings → Accounts. If a password is forgotten, `nozcast password <name>` gives a new one to the account of that name, and to the first administrator when no name is given.

5. In your reverse proxy (Pangolin, Traefik, Nginx…), create the resource `nozcast.example.com` pointing to `NOZCAST_LISTEN`. Two points to check:
   - the authentication of the proxy must let at least `/rss/` and `/api/` through, otherwise podcast apps and the Android app stay out. Nozcast protects everything itself, except `/healthz` and the sign-in page;
   - the proxy must pass `X-Forwarded-For` and `X-Forwarded-Proto` (Traefik does), and you should set `NOZCAST_TRUSTED_PROXIES` in `deploy/.env` to the proxy's IP or CIDR (for instance `127.0.0.1,172.16.0.0/12`). Without `NOZCAST_TRUSTED_PROXIES`, Nozcast ignores `X-Forwarded-For` so LAN clients cannot spoof it, and all proxied visitors share the proxy IP for sign-in rate limiting.

   Nozcast compresses its pages itself, so there is nothing to turn on in the proxy.

   `NOZCAST_LISTEN=127.0.0.1:8088` assumes that the proxy runs on the same machine, outside Docker or on the host network. Otherwise, use the local address of the server.

If the downloads folder is not mounted, Nozcast refuses to start instead of writing somewhere else: it looks for the `.nozcast-downloads` file at its root. A folder created by a previous version, with `.nozcast-archive`, is recognized and its file is renamed at startup.

## Searching for new podcasts

The search page also queries the public Apple Podcasts directory (`itunes.apple.com`, no account or key), to find the feed of a podcast and subscribe to it. Only the searched words leave the server, over HTTPS, and the covers of the results go through Nozcast: the browser never contacts Apple. If the server has no access to the Internet, the page says so and the library stays usable; a podcast can always be added with the address of its feed. When you add a podcast by its page on Apple Podcasts, only the number and the country in that address are sent, to the same directory. The API (`GET /api/v1/directory` and `/api/v1/directory/image`) gives the same search to the Android app, with the same 15-minute memory; an Apple outage becomes a 502 error there.

## Streaming and covers

An episode can be listened to without being downloaded. The browser (or the app) asks Nozcast for the audio, which asks the host of the podcast and passes it on as it comes, without keeping it. Seeking in the episode is passed on (`Range`): it works if the host accepts it, as almost all of them do.

- The host sees a request coming from the server, named `Nozcast/…`, never the browser nor the session of the listener.
- If the host does not give the audio (episode removed, link expired), the player says so and the API answers 502: a download would fail the same way.
- A streamed episode is not kept. To keep it, download it from its page.

Covers follow the same idea. For a downloaded episode, the image is the one stored next to the file. Otherwise Nozcast asks the host for it, keeps it in `NOZCAST_DATA_DIR/thumbs/originals/` (512 MB at most: the oldest are removed beyond that) and asks again after 14 days. An episode without an image of its own shows the cover of the podcast. This folder is only a display cache: it can be emptied safely, it is outside the downloads folder and does not need a backup.

The shape of the sound, which a player draws along the seek bar to show the calm and the loud passages, is worked out by the server itself, and only for an MP3 it has downloaded. It reads the file the first time somebody asks for it, one episode at a time, and keeps the result (less than a kilobyte) in `NOZCAST_DATA_DIR/waveforms/`. That folder can be emptied safely too.

## Monitoring

`/healthz` answers `{"status":"ok","version":"..."}`. Docker queries it too (`docker ps` shows `healthy`). Administrators also have a system health and activity log page at `/systeme`. The logs are JSON:

```bash
docker compose logs -f --no-log-prefix
```

### Being told when a feed disappears

In `deploy/.env` (never versioned), add the address that will receive the sentence, for instance an ntfy topic that only you know, then restart with `docker compose up -d`:

```bash
NOZCAST_NOTIFY_URL=https://ntfy.example.com/a-long-secret-name
NOZCAST_FEED_ALERT_DAYS=3
```

A feed that has been failing for `NOZCAST_FEED_ALERT_DAYS` days (3 by default) without a single successful check is announced once, and shown as a banner on the home page (even without a notification). The address never appears in the logs. If the message does not arrive, look for "announcement not sent" in the logs: sending is retried about every 15 minutes.

## Limiting the copies of a podcast

A podcast in automatic mode can keep only its N most recent copies (Settings of the podcast, "Scheduling" tab, "Copies kept"; see `docs/features.md`). There is nothing to set on the server. The rule is applied about once an hour and logs one line per file: `docker compose logs nozcast | grep "audio removed"`.

A deleted copy cannot be restored, and cannot be downloaded again when its host no longer has the file. To stop deleting, choose "Keep everything" in the podcast: the episodes already deleted can be downloaded again one by one.

## Backing up

The downloads folder holds the audio, the metadata and the copies of the feeds. The accounts, the listening positions, the queue, the tokens and the podcasts without files are only in the database.

**Automatic backup.** Nozcast copies the database once a day, while the server runs, into `NOZCAST_DATA_DIR/backups/` (`nozcast-YYYY-MM-DD.db`). It does so at startup if there is no copy of the day yet, then whenever the date changes. It keeps the `NOZCAST_BACKUP_KEEP` most recent ones (7 by default) and removes the oldest. Only files with that name are removed. The backups asked for on the **System** page (`nozcast-manual-<date>-<time>.db`) are counted apart: the last 10 are kept, and an older one is removed when a new one is made. To keep one for good, copy or rename it. `NOZCAST_BACKUP_KEEP=0` turns the automatic backup off. The copies are on the same disk as the database: they protect against a mistake or a failed migration, not against the loss of the disk.

**Backup on demand**, for instance before an update:

```bash
docker compose exec -T nozcast /nozcast backup /data/before-update.db
```

The files contain the secret addresses of the local feeds: do not share them. Copy a backup somewhere other than this disk from time to time. Nozcast never overwrites an existing file.

## Restoring the database

1. `docker compose stop`
2. Replace `nozcast.db` with the backup in `/opt/nozcast-data`, and delete `nozcast.db-wal` and `nozcast.db-shm` if they exist.
3. Check that the file belongs to `NOZCAST_USER`, then `docker compose start`.

## Rebuilding the database from the downloads

Without a backup, start from an empty database folder, with the server stopped:

```bash
docker compose run --rm nozcast rebuild
```

Then create the account again. The addresses of the local feeds will have changed: subscribe again in your podcast app.

Each podcast comes back the way it was followed: subscribed or not, and with its download mode, which are written in its `podcast.json`. A folder that does not say so (written by a version before 0.13.0 and never seen by a later one) comes back unsubscribed, so that nothing is downloaded by mistake. The other settings of a podcast (check interval, "keep the N most recent" rule, groups) go back to their default.

If the command stops before the end, start again from an empty database folder.

## Checking the downloads

Reads every audio file again and compares its fingerprint with the one of the download. Run it once a month, for instance:

```bash
docker compose exec -T nozcast /nozcast check
```

## Updating

1. Back up the database: migrations are applied at startup and cannot be undone. The [changelog](../CHANGELOG.md) names the ones of each version.
2. Change `NOZCAST_VERSION` in `.env`.
3. With the published image (`NOZCAST_IMAGE` in `.env`): `docker compose pull && docker compose up -d --no-build`. Built from the source: `docker compose up -d --build`.

To go back: put the old version back **and** the backup made before the update.

When there is a newer version, the administrators see it at the bottom of the menu and in Settings; nothing is installed.

### Version check and anonymous statistics

Once a day, the server sends one message to the service of Nozcast, which answers with the number of the latest version. The same message counts the servers. This is a whole message:

```json
{
  "version": "0.18.0",
  "used": ["web", "android"],
  "first_ever": false,
  "first_of_week": true,
  "first_of_month": false,
  "install_week": "2027-W01"
}
```

| Field | What it says |
| --- | --- |
| `version` | the version of the server |
| `used` | how it was used since the last message: in a browser (`web`), as an installed web app (`pwa`), with the Android app (`android`) |
| `first_ever` | this is the first message of a new server |
| `first_of_week`, `first_of_month` | this is its first message of the week, of the month: each server counts once |
| `install_week` | the week it was installed, in the first message of each week and for 12 weeks only |

There is no identifier, and nothing about your podcasts, your accounts or your listening. What the service keeps cannot be traced back to a server: each message only adds one to the numbers of the day. It runs on Cloudflare, which sees the address of your server like any site you open; the service itself neither reads it nor stores it, and its logs are off. Its code is in [`collector/`](../collector/).

If the service does not answer, the server reads the number of the latest version in a small public file on GitHub instead.

To turn it off, untick the box when you create the first account, or later in **Settings > Updates and anonymous statistics**. Nothing is sent to anybody any more, and Nozcast no longer tells you about new versions. `NOZCAST_UPDATE_CHECK=false` does the same and removes the box. Settings also shows the next message as it will be sent.

A new server sends its first message once the first account is created with the box ticked. A server that was just updated, or whose account was created with `nozcast password`, waits until the next day, which leaves time to turn it off. The choice is kept in `update-check.json`, in the data folder, next to the database.

## Importing Audiobookshelf

The Audiobookshelf folder is mounted read-only. Stop Nozcast during the import (`docker compose stop`).

Compare, without copying anything:

```bash
docker compose run --rm -v /opt/audiobookshelf:/abs:ro nozcast abs /abs/config/absdatabase.sqlite /abs/podcasts
```

Copy one podcast, then listen to the result before going on:

```bash
docker compose run --rm -v /opt/audiobookshelf:/abs:ro nozcast abs --copy "The Lighthouse Hour" /abs/config/absdatabase.sqlite /abs/podcasts
```

`--copy-all` copies everything. Each copy is compared with the original. An interrupted copy resumes where it stopped if the same command is run again. An unknown podcast arrives without a subscription: its episodes can be listened to right away, and its feed is followed only once you subscribe (podcast page, or `nozcast subscribe <id>`).

Import **before** subscribing: the copied episodes are then not downloaded a second time (and subscribing never downloads an episode that is already in the feed anyway).
