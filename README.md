# Call4Paper — Bangladesh Conference Deadline Tracker

> Academic conferences in Bangladesh are scattered across 80+ university websites with no central index. Researchers miss submission deadlines because there is no single place to track them. Call4Paper solves this.

---

## The Problem

Bangladesh has **83+ universities** hosting academic conferences annually — ICCIT, ICECE, BECITHCON, ICCHE, SPICSCON, PEEIACON, and dozens more. But:

- Deadlines are buried in individual university homepages, often updated silently
- No centralized conference calendar exists for Bangladesh
- Researchers rely on word-of-mouth or manual checking
- By the time a conference is shared on social media, submission deadlines have often passed
- Conference details change (deadline extensions, venue shifts) with no notification system

## The Solution

A **three-component pipeline** that discovers, extracts, and distributes conference deadlines automatically:

```
┌─────────────────────────────────────────────────────────────────┐
│                     SCRAPER PIPELINE (Go)                       │
│  72 university homepages + curated sources, one config file     │
│  → pattern classifier → headless Chrome → Groq gpt-oss-120b     │
│  → PostgreSQL (Neon) → Telegram channel + FCM push               │
└──────────────┬──────────────────────────┬───────────────────────┘
               │                          │
               ▼                          ▼
    ┌─────────────────┐      ┌──────────────────────┐
    │  TELEGRAM BOT   │      │     GO BACKEND       │
    │  Channel posts  │      │   REST API + FCM      │
    │  + daily digest │      │   Auth + Bookmarks    │
    └─────────────────┘      │   + Push notifs       │
                             └──────────┬───────────┘
                                        │
                                        ▼
                           ┌──────────────────────┐
                           │   ANDROID APP         │
                           │   (Kotlin + Compose)  │
                           │   Calendar + Bookmarks│
                           │   + Deadline alerts   │
                           └──────────────────────┘
```

### How Discovery Works

The scraper runs **4× daily** via GitHub Actions. Candidate URLs come from two discovery runners — both driven by the single `config/sources.json` — and pass through one classifier (`go_based_scraper/internal/conf` patterns + `internal/pipeline` precheck):

1. **University Homepage Scanning** — scans the 72 `regular` university homepages for outbound links. A link is a candidate only when it carries a *positive* conference signal — an acronym-shaped host label (`icerie.sust.edu`), a known conference acronym, explicit CFP wording ("call for papers"), an event-word+year path (`/conference-2027/`) or acronym+year path (`/jicirsigc-2027`). Negative signals reject the rest: social/publisher hosts, admin path segments (`notice`, `gallery`, `admission`, …), archival wording ("past", "proceedings"), non-HTML assets, and any URL whose newest year is outside `[current−1, current+3]`. Every rejection is logged with its reason. Six homepages load at a time: plain HTTP first, then one shared headless Chrome. When a site refuses us, its latest public Internet Archive copy is read instead (up to a year old for homepages, 60 days for conference pages).

A visited link is never opened again as new, conference or not. A site that keeps one address for every edition is opened once more when the new year is live on it (QPAIN 2026, then QPAIN 2027). Two kinds of saved conference are opened again: one with a deadline in the next or last 30 days, up to three times a day, to catch extensions; and, once a week, one that has not started and has no open deadline (it may announce one, or be postponed), or whose deadline is later than the conference itself.

2. **Curated conference sources** — the `path_probe` / `subdomain_probe` entries: year-templated URL probing (`/{year}/`, `?year=`, …) and prefix+year subdomain sweeps for prioritised universities. Certificate-transparency discovery (crt.sh) runs as an independent fail-open sweep: every never-seen `.ac.bd`/`.edu.bd` host from the certificate log is filtered through the same hostname classifier before it can become a candidate.

### How the Resolver Stays Current

Static config (`config/sources.json`: base URLs, candidate patterns, cadence — what a human curated) is separate from dynamic state (`source_state` table: `last_confirmed_year`, `working_candidate`, `consecutive_failures` — what the code learned by running). Four behaviours keep edition URLs correct with zero config edits at year rollover:

1. **Self-advancing anchor** — cadenced sources probe from `max(file's last_known_year, confirmed year)`, so the window stays "confirmed edition + one cycle" forever instead of growing from a fixed point.
2. **Learned pattern first** — the candidate pattern that worked last time is tried first (usually resolving on the first request); a long-working pattern that suddenly fails logs as possible organizer drift, distinct from a source that never resolved cleanly.
3. **Strong verification** — a year must appear in `<title>` or outnumber the previous year's mentions in the body, so stale pages served at new URLs (or one stray footer mention) don't pass.
4. **Discovery as drift net** — when known patterns miss, the homepage is crawled for any link carrying the target year, catching URL restructures no static list anticipated. The bare homepage itself is only accepted last, so it can never shadow discovery.

### How Extraction Works

Each candidate is passed to **Groq `gpt-oss-120b`** (OpenAI-compatible API) through three layers built for unattended free-tier operation:

- **Focused input** (`internal/conf` text focus) — important-dates tables routinely sit 20k+ characters into a homepage. Instead of truncating to the first 8k chars, the page head plus every date/deadline-mentioning region (ranked, date-bearing regions first) is sent within a 14k budget.
- **JSON repair** (`internal/extract`) — fence-wrapped, trailing-comma and token-truncated replies are salvaged instead of burning retry calls.
- **Strict sanitisation** (`internal/conf`) — dates are parsed leniently but accepted strictly: placeholders ("TBA"), impossible calendar dates, implausible years, and post-conference deadlines are dropped before storage; end-before-start ordering is enforced.

The model returns title, dates, city, organizer, category, description, confidence, and both submission deadlines with their quoted page context. Validation then catches abstract↔full-paper swaps (two-way only), mislabelled contexts (including "camera ready" / "registration" wording), and all-deadlines-past stale editions — each classified as *permanent* (page property, never retried) or *transient* (retry with widening backoff).

API keys run in a per-key pool (`internal/extract/pool.go`): each key carries its own RPM/RPD/TPM limiters (30 rpm / 1000 rpd / 8000 tpm — the Groq free tier), requests pick a key that can serve now, 401/403 retires a key for the process, and 429s wait the provider's `Retry-After`.

### How Deduplication Works

Two layers (`internal/conf` URL canonicalisation + edition identity, in-memory index in `internal/store`):

1. **URL canonicalisation** — `http://www.X/home/`, `https://x/index.html` and `https://X` fold onto one key (scheme/host/www/index-files/tracking-params/redundant tails).
2. **Edition identity** — the same conference edition published under two different URLs is caught by `(title-acronym | significant-title-words) + edition-year`, matched in memory against an index loaded once per run. The same edition merges into the existing row; the next edition is correctly treated as new.

### How Notification Works

- **Telegram channel** — two kinds of post. One daily "UPCOMING DEADLINES" digest lists every submission deadline in the next 30 days, so a new conference appears there once its deadline is near. A separate "Deadline Updated" post goes out as soon as the verifier finds a moved deadline that is still open (`~~Sep 26~~ → Oct 25 📝`). The scraper itself never posts.
- **Android push (FCM)** — per-user alerts for bookmarked conferences (`changed` / `urgent_24h` / `approaching`) flow through a durable outbox with a delivery worker: at-least-once delivery, retry with backoff, dead-letter on permanent failure; dead tokens reported by FCM are pruned automatically. Notification dedup is durable via `notification_log` / `delivery_attempts` in Postgres (no Redis — Postgres is the single source of truth).
- **Deadline re-verification** — its own workflow (`verify`), three times a day: conferences with a deadline within 30 days either side of today are re-extracted, and validated deadline changes are applied; a change is announced only while the new deadline is still open. Conference dates and names are updated when a conference is postponed. Conferences that have not started and have no open deadline, or have one later than the conference itself, are opened once a week; backward moves are rejected unless they correct a previously misplaced value.

### How the API Stays Fast

- One query per read: a single conference SELECT resolves both deadlines and is shared by every endpoint.
- `pgx` connection pool with a server-side statement timeout (8 s); a slow query cannot pin pooled connections.
- Partial indexes on the exact predicates the hot queries use (deadline ranges, unnotified rows, soft-deleted-free user lookups).
- gzip on JSON responses.
- Rate limiting on every route: token buckets per account or address, reported with the standard `RateLimit` headers and `Retry-After`.
- An unreachable database is a 503, never an empty list or a sign-out.
- Every path is served at the root (what the app calls) and under `/api/v1`; the contract is `go_based_scraper/docs/api-spec.yaml`.
- Every write is one transaction: a sign-in, a recheck of a conference or a delivered push is saved completely or not at all, and a job that already ran today is known after a restart.
- `next_deadline` names the deadline that is still open, so a conference whose abstract deadline has passed shows its full paper date.
- Auth: Firebase (email and password with a verified address, or Google) proves who the user is; the API turns that into an HS256 JWT with a token-version counter in Postgres (revocation is a column bump — no Redis). A password reset ends every older session.

---

## Evolution

1. **Telegram bot** — scraper posting discoveries to a private channel. Solved centralised discovery; required actively watching the channel.
2. **REST API** — structured conference data, accounts, bookmarks; enabled third-party use and the app.
3. **Android app** — bookmarks, urgency colour-coding, push notifications on deadline changes, offline Room caching.

---

## Tech Stack

| Component | Technology | Purpose |
|-----------|-----------|---------|
| **Scraper** | Go, chromedp (headless Chrome) | Tiered fetch (HTTP → browser) across 72 university sites |
| **Classifier** | `go_based_scraper/internal/conf` | Single source of truth for "is this a CFP?" |
| **LLM** | Groq `gpt-oss-120b` (OpenAI-compatible, per-key rate-limit pool) | Structured extraction with JSON repair |
| **Database** | Neon PostgreSQL | Conferences, seen-links state machine, users, devices, outbox |
| **API** | Go, `pgx` pool, no Redis | REST backend; Postgres is the single source of truth |
| **Auth** | Firebase Auth + JWT | Email and password or Google, verified address, password reset, revocable sessions |
| **Telegram** | Bot API | Deadline changes, daily digest |
| **Android** | Kotlin, Compose, Material3, Hilt, Room | Calendar, bookmarks, offline cache, push |
| **Push** | Firebase Cloud Messaging | Targeted alerts via durable outbox, dead-token pruning |
| **CI/CD** | GitHub Actions | scrape 4×/day, verify 3×/day, digest 1×/day, Postgres-backed Go test suite |

---

## Key Numbers

| Metric | Value |
|--------|-------|
| University domains scraped | **72** (plus curated conference sources, all in `config/sources.json`) |
| Runs per day | **4** scrapes, **3** deadline checks, **1** digest |
| LLM extraction capacity | **2,000 requests/day** (2 keys × 1,000, Groq free tier) |
| Confidence threshold | **≥0.75** |
| Notification window | **30 days** before deadline |
| Deadline types tracked | **2** (abstract, full paper — announced; others dropped pre-storage) |
| API rate limits | **60 reads/min**, **30 writes/min** per user, **10 sign-ins/min** per address |
| Tests | **246 unit** (+68 with Postgres or the Firebase emulator, run in CI) |
| Android min / target SDK | **24 / 35** |

---

## Architecture Decisions

- **One classifier for all discovery** — homepage anchors and special-source pages answer to the same accept/reject rules, so a fix in one place improves both, and every rejection names its reason in the logs.
- **Permanent vs transient validation failures** — a page whose own text contradicts an extraction ("abstract" field labelled "camera ready") can never yield a different answer on retry; those URLs are terminal immediately instead of burning retries.
- **Identity dedup before extraction** — same-edition-different-URL duplicates are caught by a dict lookup against an in-memory index loaded once per run, not after paying for an LLM call. This replaced a manually-run SQL cleanup script.
- **Batched DB writes everywhere** — discovery used to open one connection per link (~72 homepages → hundreds of inserts/run); seen-link statuses, domain strategies and source-state rows now persist in one round-trip each.
- **One config for all discovery** — `config/sources.json` replaced `universities.json` / `special_sources.json` / `specials.json` (all retired and git-ignored); each entry's `type` identity decides how its live URLs are built.
- **Static config, learned state** — edition math never hardcodes a year: the probe window derives from `max(last_known_year, last_confirmed_year)` at runtime, and the learned `working_candidate` doubles as a drift detector.
- **Legacy columns retired and dropped** — `submission_deadline(_2)` are gone from the schema; only the named deadline columns are read or written.
- **One pool everywhere** — scraper and API both run on `pgx` pools with server-side statement timeouts; Postgres is the single source of truth (Redis was dropped: no cache-generation counters, no sent-markers to keep in sync).
- **Revocation fails closed** — JWT revocation is a `users.token_version` bump in Postgres; a token check never passes because an external cache was down.
- **Idempotent internal endpoints** — every `/internal/*` job is gated by a shared secret (`X-Notify-Secret`) and claims its run in Postgres in the same transaction as the pushes it queues, so a repeat, even after a restart, is answered with "already sent".
- **Room cache** — the Android app works offline after first load with TTL-based freshness.

---

## Repository Layout

| Path | Contents |
|------|----------|
| `go_based_scraper/` | Go module: scraper, Telegram digest, API and worker |
| `config/sources.json` | Every site the scraper watches |
| `db/` | `schema_base.sql`, `maint.sh`, and one-off scripts in `cleanup/` |
| `.github/workflows/` | `scrape` (4×/day), `verify` (3×/day), `telegram` (daily digest), `app-push` (Android pushes; off until the API is back), `ci` (tests and Docker images), `db-check` (manual) |
| `Call4Paper/` | Android app |
| `docs/` | App worklist, migration plan, architecture diagram |
| `render.yaml` | API deployment: one free Render service |

---

## Operations

```bash
cd go_based_scraper

# Unit + race tests (no database needed)
go test -race ./...

# Full suite including SQL integration tests (needs PostgreSQL 16+)
createdb conftest_go
psql -d conftest_go -f ../db/schema_base.sql
TEST_DATABASE_URL=postgresql://... DATABASE_URL=postgresql://... go test -tags integration -p 1 ./...
```

`db/schema_base.sql` is the single canonical schema (applied in CI to prove idempotency). There are no versioned migration files: schema changes are applied by hand in the Neon SQL editor while the work happens, and `schema_base.sql` is updated in the same commit. One-off data cleanups live in `db/cleanup/dedup.sql` (manual ops script); `db/maint.sh verify` runs the full backup/restore + least-privilege gate.

The CI pipeline (`.github/workflows/ci.yml`) builds the schema from nothing on every push, then runs format/vet/race tests, the Postgres-backed integration suite, and builds both Docker images.

Deployment: `scrape`, `verify` and `telegram` run on GitHub Actions schedules (a manual `scrape` is a dry run unless unticked); the API, which also delivers the pushes, is one free Render service (`render.yaml`); Neon Postgres — no Redis.

---

## Future Work

- [ ] **Email notifications** — weekly digest for users who prefer email over push
- [ ] **Conference recommendations** — suggestions based on bookmark history and research interests
- [ ] **Deadline countdown widget** — Android home-screen widget showing nearest deadlines
- [ ] **Multi-language support** — Bengali UI for broader accessibility
- [ ] **Paper submission tracker** — let users mark which conferences they've submitted to and track review status
- [ ] **ICLR/NeurIPS/ICML integration** — expand beyond Bangladesh to major international conferences
- [ ] **Smart reminders** — increase notification frequency as a deadline approaches (weekly → daily → hourly)
- [ ] **Previous-deadline exposure in the API contract** — surface `deadline_previous` so the app can show "extended" chips like the Telegram channel does (see `docs/ANDROID_APP_TODO.md`)
- [ ] **iOS app** — SwiftUI companion for iPhone users
- [ ] **Web dashboard** — browser interface for researchers without Android devices

See [`docs/ANDROID_APP_TODO.md`](docs/ANDROID_APP_TODO.md) for the deferred app-level worklist.

---

## License

Private — All rights reserved.
