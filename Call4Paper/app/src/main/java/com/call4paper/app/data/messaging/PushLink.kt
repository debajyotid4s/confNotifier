package com.call4paper.app.data.messaging

import android.net.Uri

const val CONFERENCE_LINK = "call4paper://conference/"
const val UPCOMING_LINK = "call4paper://upcoming"
const val BOOKMARKS_LINK = "call4paper://bookmarks"

/** The screen a push opens: its conference, else the list of upcoming ones. Null for a normal start. */
fun pushLink(conferenceId: String?, screen: String?): Uri? = when {
    conferenceId?.toIntOrNull() != null -> Uri.parse(CONFERENCE_LINK + conferenceId)
    screen != null -> Uri.parse(UPCOMING_LINK)
    else -> null
}
