package com.call4paper.app.data.conferences

import android.content.Context
import android.util.Log
import com.call4paper.app.data.local.ConferenceDao
import com.call4paper.app.data.local.ConferenceEntity
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.remote.ApiService
import com.call4paper.app.data.remote.ConferenceDto
import com.call4paper.app.di.AppScope
import com.call4paper.app.di.NetworkModule
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import java.io.IOException
import java.time.LocalDate
import java.time.ZoneOffset
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "ConferenceRepository"
private const val FRESH_MS = 15 * 60 * 1000L

/** An awake server answers within a second or two. */
private const val WAKING_AFTER_MS = 4_000L

/** How the saved list stands to the backend's. */
data class SyncState(
    val refreshing: Boolean = false,
    /** The server is taking its time: it was asleep. */
    val waking: Boolean = false,
    val problem: SyncProblem? = null,
    /** When the list shown was fetched, in milliseconds. 0 while that is not known. */
    val updatedAt: Long = 0
)

enum class SyncProblem { OFFLINE, SERVER }

/** The list that comes with the app, for the first start. */
@Serializable
data class StarterList(val saved: String, val conferences: List<ConferenceDto>)

/**
 * The conferences. Screens show the saved list at once; one request brings the whole list
 * up to date behind them.
 */
@Singleton
class ConferenceRepository @Inject constructor(
    @ApplicationContext private val ctx: Context,
    private val api: ApiService,
    private val dao: ConferenceDao,
    private val settings: Settings,
    @AppScope private val scope: CoroutineScope
) {
    private val _sync = MutableStateFlow(SyncState())
    val sync: StateFlow<SyncState> = _sync.asStateFlow()
    private var job: Job? = null

    val conferences: Flow<List<ConferenceEntity>> = dao.observeAll()

    fun conference(id: Int): Flow<ConferenceEntity?> = dao.observe(id)

    /**
     * Fetches the list, unless that was done in the last 15 minutes and [force] is false.
     * Runs on when the screen is closed. The returned job ends with the refresh.
     */
    @Synchronized
    fun refresh(force: Boolean = false): Job {
        job?.takeIf { it.isActive }?.let { return it }
        return scope.launch {
            loadStarterList()
            val age = System.currentTimeMillis() - settings.listUpdatedAt
            if (force || age !in 0..FRESH_MS) fetch()
        }.also { job = it }
    }

    private suspend fun loadStarterList() {
        if (dao.count() == 0) try {
            val text = ctx.assets.open("conferences.json").use { it.readBytes().decodeToString() }
            val list = NetworkModule.json.decodeFromString<StarterList>(text)
            dao.replaceAll(list.conferences.map { it.toEntity() })
            settings.listUpdatedAt = LocalDate.parse(list.saved).atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli()
        } catch (e: Exception) {
            if (e is CancellationException) throw e
            Log.e(TAG, "starter list", e)
        }
        _sync.update { it.copy(updatedAt = settings.listUpdatedAt) }
    }

    private suspend fun fetch() {
        _sync.update { it.copy(refreshing = true, waking = false) }
        val slow = scope.launch {
            delay(WAKING_AFTER_MS)
            _sync.update { it.copy(waking = true) }
        }
        val problem = try {
            dao.replaceAll(fetchAll().map { it.toEntity() })
            settings.listUpdatedAt = System.currentTimeMillis()
            null
        } catch (e: Exception) {
            if (e is CancellationException) throw e
            Log.w(TAG, "refresh failed", e)
            if (e is IOException) SyncProblem.OFFLINE else SyncProblem.SERVER
        } finally {
            slow.cancel()
        }
        _sync.value = SyncState(problem = problem, updatedAt = settings.listUpdatedAt)
    }

    /** Every page. One that was added while reading can push another onto two pages. */
    private suspend fun fetchAll(): Collection<ConferenceDto> {
        val all = LinkedHashMap<Int, ConferenceDto>()
        var offset = 0
        do {
            val page = api.getConferences(offset)
            page.associateByTo(all) { it.id }
            offset += page.size
        } while (page.size == ApiService.PAGE)
        return all.values
    }

    /** One conference that is not in the saved list yet, as from a notification. */
    suspend fun fetchOne(id: Int) = dao.save(listOf(api.getConference(id).toEntity()))
}
