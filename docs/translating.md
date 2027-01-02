# Translating Nozcast

Nozcast is in French and English. A new language is welcome if you speak it well: a text that nobody read again in its own language is worse than the English one. Open an issue first, so that two people don't translate the same language.

## The web interface

1. Copy `internal/i18n/en.json` to a file named after the code of the language, such as `it.json`, and translate the texts. The keys on the left do not change.
2. Set the four keys that describe the language:

   | Key | What to write |
   |---|---|
   | `language.name` | its name in the language itself, such as `Italiano`. It is what the Settings show |
   | `number.thousands` | what separates the thousands: `,` in English, a thin space in French |
   | `number.decimal` | the decimal mark: `.` in English, `,` in French |
   | `plural.zero` | `one` if zero takes the singular, as in French, or `other`, as in English |

3. Run `go test ./internal/i18n ./internal/store`. The tests name the keys and the placeholders that are missing.

The database only accepts `fr` and `en` as the choice of an account. The first new language needs a migration that lifts this rule. A test fails until it is there. If you don't write SQL, say so in your pull request and I'll add it.

In the texts:

- `%s` is replaced by a name or a number. When there are several, `%[1]s` and `%[2]s` can change places.
- `key.one` and `key.other` are the singular and the plural. Languages with more than two forms, such as Polish or Russian, are not possible yet.
- Keep the HTML tags and the links as they are.
- The `date.*` keys give the names of the months and the order of a date. `date.time` is a Go time layout: `15:04` for 24 hours, `3:04 PM` for 12.

`make screens` then opens every page in every language and fails when a text does not fit.

## The Android app

1. Copy `strings.xml` and `strings_settings.xml` from `android/app/src/main/res/values/` to a folder such as `values-it/` next to it, and translate them. Leave out `app_name`, which is the same everywhere. An apostrophe is written `\'`.
2. Add the language to `AppLanguage.kt`, and its name to `languageLabel` in `SettingsScreen.kt`. The name is a text like `settings_language_english`, to add in every language.
3. Run `./gradlew testDebugUnitTest lintDebug` in `android/`.

The page of the app for the stores is in `android/fastlane/metadata/android/`, one folder per language.

## Tone and words

Write as if you were explaining your own app to a friend: short sentences, everyday words, no advertising. In French, new texts say "vous"; many older ones still say "tu". A help text has two sentences at most. An error says what went wrong and what to do.

Each thing has one name, everywhere:

| English | French | Meaning |
|---|---|---|
| app | appli | the Android app |
| downloaded | téléchargé | the server has a copy of the file |
| stream | écouter en streaming | listen without a copy |
| podcast host | hébergeur | where the podcast publishes its files |
| cover | pochette | the picture of a podcast |
| subscribed, not subscribed | abonné, pas abonné | |
| played | écouté | listened to until the end, or marked by hand |
| sort, dismiss | trier, ignorer | what you do in the inbox |
| delete | supprimer | the thing is destroyed |
| remove | retirer | it only leaves a list |
| keep | garder | not cleaned up automatically |
| failed | en erreur | a download or a feed that did not work |
| account | compte | a person who signs in |
