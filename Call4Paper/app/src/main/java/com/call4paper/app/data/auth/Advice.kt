package com.call4paper.app.data.auth

private const val WEEK_MS = 7 * 24 * 60 * 60 * 1000L

/** How the app itself suggests an account to a guest. */
enum class Advice { WELCOME, WEEKLY }

/** The welcome screen when the app has never asked ([askedAt] is 0), then a reminder once a week. */
fun adviceFor(session: SessionState, askedAt: Long, now: Long): Advice? = when {
    session != SessionState.GUEST -> null
    askedAt == 0L -> Advice.WELCOME
    // Asked in the future: the clock of the phone was wrong then.
    now - askedAt >= WEEK_MS || now < askedAt -> Advice.WEEKLY
    else -> null
}
