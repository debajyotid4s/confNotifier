<p align="center">
  <img src="docs/images/logo.png" width="96" alt="Call4Paper logo">
</p>

<h1 align="center">Call4Paper</h1>

<p align="center">
  <b>Every academic conference in Bangladesh, and every submission deadline, in one place.</b>
</p>

<p align="center">
  <a href="https://github.com/debajyotid4s/confNotifier/releases/latest">Download for Android</a>
  &nbsp;·&nbsp;
  <a href="https://t.me/whenIsTheNextConferenceBro">Follow on Telegram</a>
</p>

<p align="center">
  <img src="docs/images/calendar.png" width="23%" alt="Calendar with deadlines and conference days">
  <img src="docs/images/upcoming.png" width="23%" alt="List of upcoming conferences with the days left">
  <img src="docs/images/conference.png" width="23%" alt="One conference with all its dates">
  <img src="docs/images/dark.png" width="23%" alt="The same list in dark mode">
</p>

Call4Paper is a free service for researchers, teachers and students. It watches the
websites of 72 universities in Bangladesh and 16 more conference sources, finds new calls
for papers, and shows their dates in an Android app and a Telegram channel.

## The problems it solves

| The problem | What Call4Paper does |
|---|---|
| **Calls for papers are scattered.** Each university announces its conferences on its own website, and no central list exists. | Collects them in one list that you can search by name, university or city, and filter by field. |
| **News arrives too late.** By the time a call is shared on social media, the deadline has often passed. | Looks for new conferences four times a day. |
| **Deadlines move without notice.** Extensions are common, and usually only a line on the conference page changes. | Checks close deadlines again up to three times a day, and announces the new date next to the old one. |
| **One conference has many dates.** An abstract deadline that has passed can hide a full paper deadline that is still open. | Shows the next deadline you can still meet, and the days left until it. |
| **Deadlines are easy to forget.** | Tells you every night how many days are left for the conferences you bookmarked, and whether a deadline has moved. |
| **Planning a year is hard.** | Puts deadlines and conference days in one calendar, and adds them to your own. |

## The Android app

- **No account needed** to browse the calendar, the list and every conference.
- **Works offline.** The list opens at once and is refreshed when there is a connection.
- **Bookmarks** with a free account: email or Google.
- **Two notifications:** every day the deadlines of the next 30 days, and every night
  those of your own bookmarks. One switch turns them off.
- **Share** a conference, open its website, or add it to your calendar.
- **Light and dark** design, readable with large text. Android 7 or later.

To install it, download the APK from the
[latest release](https://github.com/debajyotid4s/confNotifier/releases/latest) and open
it on your phone. The app tells you when a newer version is out.

## The Telegram channel

[The channel](https://t.me/whenIsTheNextConferenceBro) has two kinds of posts: a daily
list of the deadlines of the next 30 days, and a post when a deadline has changed. No app
and no account needed.

## How it works

```mermaid
flowchart LR
    A["University and<br>conference websites"] --> B["Find calls<br>for papers"]
    B --> C["Read and<br>check the dates"]
    C --> D[("Conference list")]
    D --> E["Android app"]
    D --> F["Telegram channel"]
    D -. check again .-> C
```

1. **Find.** The university websites are scanned for links that look like a conference.
   Notices, archives and past editions are left out.
2. **Read.** A language model reads the page and picks out the name, the place and the
   dates.
3. **Check.** A date is kept only if it makes sense: a deadline cannot be after the
   conference, for example, and one that has passed is never announced as new. The same
   conference found at two addresses is listed once.
4. **Follow.** Conferences with a close deadline are read again, so an extension reaches
   you without anyone reporting it.

> Dates are collected automatically and can be wrong or out of date. Always check the
> conference's own website before you rely on one.

## Privacy

Browsing needs no account. An account is used only for bookmarks and what the app tells you
about them. There are no ads and no usage tracking, and your data is not sold. Deleting
the account in the app removes it at once, with everything stored under it. The app shows
the full terms and privacy policy.

## For developers

| Folder | Contents |
|---|---|
| [`go_based_scraper/`](go_based_scraper) | Scraper, deadline checker, Telegram posts and REST API, in Go |
| [`Call4Paper/`](Call4Paper) | Android app: Kotlin, Jetpack Compose, Room, Hilt |
| [`config/sources.json`](config/sources.json) | The websites that are watched |
| [`db/`](db) | PostgreSQL schema |
| [`docs/`](docs) | Design notes and open work |

```bash
# Backend and scraper
cd go_based_scraper && go test ./...

# Android app: Call4Paper/README.md says how to set it up
cd Call4Paper && ./gradlew testDebugUnitTest
```

The API is described in [`api-spec.yaml`](go_based_scraper/docs/api-spec.yaml).

**Is a conference missing, or a date wrong?**
[Open an issue](https://github.com/debajyotid4s/confNotifier/issues) with a link to the
conference's website.

## Next

- Bengali version
- Home screen widget with the nearest deadlines
- Email digest
- Web version and iOS app

## Licence

All rights reserved. The app uses the fonts Source Serif 4, Inter and IBM Plex Mono (SIL
Open Font License) and Material icons (Apache License 2.0).
