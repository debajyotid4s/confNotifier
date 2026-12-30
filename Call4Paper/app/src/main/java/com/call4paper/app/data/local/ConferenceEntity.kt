package com.call4paper.app.data.local

import androidx.room.Entity
import androidx.room.PrimaryKey

/** One conference as the API last described it. Dates are "2027-04-20". */
@Entity(tableName = "conferences")
data class ConferenceEntity(
    @PrimaryKey val id: Int,
    val title: String,
    val website: String? = null,
    val startDate: String? = null,
    val endDate: String? = null,
    val city: String? = null,
    val organizer: String? = null,
    val category: String? = null,
    val abstractDeadline: String? = null,
    val fullPaperDeadline: String? = null,
    val abstractDeadlinePrevious: String? = null,
    val fullPaperDeadlinePrevious: String? = null,
    val description: String? = null
)

/** A conference the signed-in user has bookmarked. The backend keeps the original. */
@Entity(tableName = "bookmarks")
data class BookmarkEntity(@PrimaryKey val conferenceId: Int)
