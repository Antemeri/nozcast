# Contributing to Nozcast

Issues and pull requests are welcome. A small fix can go straight to a pull request. For a new feature, a new dependency or a large change, open an issue first so that we agree on it before you write the code.

If you found a security problem, [report it privately](https://github.com/Antemeri/nozcast/security/advisories/new) instead of opening an issue.

## Getting started

You need Go 1.27 or newer for the server, and Android Studio for the app, which is in `android/`.

```bash
make hooks    # once per clone: blocks commits that contain a secret or personal data
make dev      # starts the server on http://localhost:8080
```

On Windows without `make`, enable the hook with `git config core.hooksPath .githooks`.

To try the app without a server, run `python tools/fake_server.py` in `android/`. It serves made-up podcasts. In the emulator, connect to `http://10.0.2.2:8080` with the token `noz_example`.

The code layout and the other commands are in [docs/features.md](docs/features.md#code-layout).

## Before you open a pull request

- **Server:** run `make check`. If you changed a page, run `make screens` too (it needs Chrome or Chromium).
- **App:** run `./gradlew testDebugUnitTest lintDebug` in `android/`.
- **API:** change the code, `internal/api/openapi.yaml` and the tests in the same commit. The app on a phone can be older than the server, so add fields instead of renaming or removing them.
- **Texts:** write them in English and in French. [docs/translating.md](docs/translating.md) has the tone and the words to use, and explains how to add a language.
- **Examples and tests:** use made-up podcasts and `example.com` or `example.org`, never real ones.

Two rules hold everywhere in the code. Downloaded files must stay readable without Nozcast. An audio file is only deleted by the "keep the most recent" rule, which is off by default.

## Commits

Messages are in English and follow [Conventional Commits](https://www.conventionalcommits.org), with the part of the project in brackets: `fix(server): …`, `feat(android): …`. The usual ones are `server`, `api`, `web`, `android`, `docs` and `ci`.

By taking part, you agree to follow the [code of conduct](CODE_OF_CONDUCT.md).
