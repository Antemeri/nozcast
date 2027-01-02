# Collector

The service that Nozcast servers ask for the latest version, once a day. It counts them as they pass, and knows none of them: a message only adds one to the numbers of the day. What a message holds: [Version check and anonymous statistics](../docs/operations.md#version-check-and-anonymous-statistics).

It is a [Cloudflare Worker](https://developers.cloudflare.com/workers/) with a D1 database. Everything is in `src/index.js`, and everything it keeps is in `migrations/`. You don't need it to run Nozcast.

| Request | Answer |
| --- | --- |
| `POST /v1/check` | the latest version: `{"latest": "0.18.0"}`. It comes from `version.txt`, which each release puts on GitHub, read at most every 30 minutes |
| `GET /v1/counts?since=2027-01-31` | the numbers of each day, for whoever has the token (`Authorization: Bearer …`) |

What is counted each day, in the table `counts`:

| `what` | `label` | `n` |
| --- | --- | --- |
| `server` | version | messages: the servers of that day |
| `web`, `pwa`, `android` | version | servers used that way |
| `first` | version | new servers |
| `week`, `month` | version | servers that had not sent anything yet that week, that month |
| `install_week` | week, such as `2027-W01` | servers installed that week that are still there, added up over a week |

## Tests

With Node 22.19 or later. They run the Worker on this machine and need no account.

```bash
npm ci
npm test
```

## Putting it online

Once, to create the database:

```bash
npx wrangler login
npx wrangler d1 create nozcast
```

The second command gives a `database_id`: add it to `d1_databases` in `wrangler.jsonc`. It is not a secret.

Then, for the first time and after each change:

```bash
npm run deploy
```

Last, choose a long random token to read the counts. Without it, nobody can:

```bash
npx wrangler secret put READ_TOKEN
```

The servers look for the service at the address in `internal/updates/updates.go` (`service`).
