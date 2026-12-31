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

Then publish a GitHub release with the APK and a tag such as `v1.3.1`. The app reads the
tag once a day to say that a new version is out. Publishing also starts the *App update*
workflow, which sends every phone one notification about it. A tap opens the download on
GitHub. Versions before 1.3.1 cannot open a web page from a notification, so there it opens
a page of the app whose "Official Website" button does.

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
  on every phone. The backend makes up a user name for each new account
  (`auth_username.go`), which the Account page shows.
- **Offline first.** The list comes from Room and is refreshed behind it. A new
  install starts with the list in `assets/`, because the free server sleeps when unused
  and its first answer can take a minute.
- **Bookmarks** change at once on the phone. A change the backend does not have yet
  is sent again later.
- **Two notifications.** Every day everybody gets the deadlines of the next 30 days, as in
  the Telegram digest: a push from the backend to the topic `all_users`. Every night after 9
  the phone itself (`BookmarkReminder`) tells how many days are left for the user's own
  bookmarks, and which of their deadlines moved. That needs neither push nor a connection.
- **Notifications are on** until the user turns them off on the Account page. Android 13
  and later want the user's permission: the app asks for it at the first start, and once
  more at the first bookmark. `PushRegistrar.sync` keeps Firebase and the backend in step
  with the switch.
- **Deadlines.** A conference shows its first deadline that is still open. Once the
  abstract deadline has passed, that is the full paper one.

The API contract is `../go_based_scraper/docs/api-spec.yaml`; open work is in
`../docs/ANDROID_APP_TODO.md`.
