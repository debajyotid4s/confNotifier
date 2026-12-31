# Call4Paper — Android app

Kotlin, Compose, Hilt, Room and Retrofit; minSdk 24, target 35.

## Build

1. Open `Call4Paper/` in Android Studio (Java 17).
2. Put the `google-services.json` of your Firebase project in `app/`. For Google sign-in,
   Firebase must know the SHA-1 of every key that signs the app.
3. Run. No secret is in git.

A release needs `keystore.properties` and the keystore, both kept out of git. Every
release must be signed with the same key, or phones refuse the update. Before one,
raise `versionCode` and `versionName`, and refresh the starter list:

```bash
curl -s 'https://confnotifier.onrender.com/conferences?limit=100' \
  | jq -c "{saved: \"$(date +%F)\", conferences: .}" > app/src/main/assets/conferences.json
./gradlew assembleRelease
```

The GitHub release needs a tag such as `v1.3.1`: the app reads it to say that a new
version is out.

## Test

```bash
./gradlew testDebugUnitTest             # no phone needed
./gradlew connectedDebugAndroidTest     # storage, on a phone or an emulator
```

A debug build can use a backend and a Firebase Auth emulator on the same computer, so
sign-up, password reset and deletion can be tried without touching real accounts:

```bash
./gradlew installDebug -PapiUrl=http://10.0.2.2:8088/ -PauthEmulator=10.0.2.2:9099
```

## Where things are

| Package | Contents |
|---|---|
| `data/conferences` | The list: loading, dates and status, search and filters, calendar |
| `data/bookmarks`, `data/reminders` | Bookmarks, and the reminders made on the phone |
| `data/auth`, `data/messaging` | Session, push token, notifications |
| `data/local`, `data/remote` | Room, settings, the encrypted token; the API |
| `ui/`, `feature/auth` | Screens; `ui/theme` holds every colour and text style |

## How it works

- **Guests** see everything. Only a bookmark needs an account: the tapped conference is
  kept and saved once the user has signed in. A new install starts with a welcome screen
  (Google, email, or go on as a guest), and guests are reminded once a week that they can
  sign in (`Advice.kt`).
- **Sign-in.** Every way in goes through Firebase: email and password (with a verified
  address) or Google. Firebase remembers the user on the phone, so the app starts signed
  in, also offline. `SessionManager` trades that for the backend's own token, which lasts
  a week and is renewed when a request needs it. A password reset signs the account out
  on every phone.
- **Offline first.** The list comes from Room and is refreshed behind it. A new
  install starts with the list in `assets/`, because the free server sleeps when unused
  and its first answer can take a minute.
- **Bookmarks** change at once on the phone. A change the backend does not have yet
  is sent again later.
- **Reminders** come 7, 3 and 1 days before a bookmarked deadline, from the phone itself
  (`ReminderWorker`), so they need neither push nor the server.
- **Pushes** tell about a deadline that moved. Tapping one opens its conference.
- **Deadlines.** A conference shows its first deadline that is still open. Once the
  abstract deadline has passed, that is the full paper one.

The API contract is `../go_based_scraper/docs/api-spec.yaml`; open work is in
`../docs/ANDROID_APP_TODO.md`.
