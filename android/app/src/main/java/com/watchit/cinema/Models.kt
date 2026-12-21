package com.watchit.cinema

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import mobilecore.Mobilecore
import org.json.JSONArray
import org.json.JSONObject

data class HeroItem(
    val title: String,
    val url: String,
    val bannerUrl: String,
    val year: String,
    val rating: String,
)

data class MediaCard(
    val title: String,
    val subtitle: String,
    val url: String,
    val posterUrl: String,
    val rating: String,
    val year: String,
    val type: String,
    val isDubbed: Boolean,
    val isHardsub: Boolean,
    val genres: List<String>,
)

data class MediaSection(
    val id: String,
    val title: String,
    val moreUrl: String,
    val items: List<MediaCard>,
)

data class HomePage(
    val hero: List<HeroItem>,
    val sections: List<MediaSection>,
)

data class SearchItem(
    val id: String,
    val title: String,
    val titleFa: String,
    val url: String,
    val posterUrl: String,
    val rating: String,
    val year: String,
    val type: String,
    val metaData: String,
    val isDubbed: Boolean,
    val isHardsub: Boolean,
)

data class Person(
    val name: String,
    val role: String,
    val photoUrl: String,
    val url: String,
)

data class DownloadItem(
    val label: String,
    val quality: String,
    val encoder: String,
    val size: String,
    val url: String,
    val isFolder: Boolean,
    val audioKind: String,
)

data class QualityTier(
    val key: String,
    val label: String,
    val shortLabel: String,
    val quality: String,
    val encoder: String,
    val audioKind: String,
    val resolution: Int,
    val items: List<DownloadItem>,
)

data class DownloadGroup(
    val title: String,
    val kind: String,
    val tiers: List<QualityTier>,
    val items: List<DownloadItem>,
)

data class SeasonBlock(
    val title: String,
    val badge: String,
    val groups: List<DownloadGroup>,
    val directTiers: List<QualityTier>,
    val folderLinks: List<DownloadItem>,
)

data class MediaDetail(
    val url: String,
    val title: String,
    val bannerUrl: String,
    val posterUrl: String,
    val rating: String,
    val imdbId: String = "",
    val satisfaction: String,
    val year: String,
    val runtime: String,
    val ageRating: String,
    val country: String,
    val genres: List<String>,
    val plot: String,
    val cast: List<Person>,
    val isSeries: Boolean,
    val isDubbed: Boolean,
    val isHardsub: Boolean,
    val movieGroups: List<DownloadGroup>,
    val seasons: List<SeasonBlock>,
    val relatedTitle: String,
    val related: List<MediaCard>,
)

data class QualityOption(
    val label: String,
    val shortLabel: String,
    val groupTitle: String,
    val audioKind: String,
    val resolution: Int,
    val item: DownloadItem,
    val playlist: List<DownloadItem>,
    val playlistIdx: Int,
)

data class FolderTiersResult(
    val tiers: List<QualityTier>,
    val totalEpisodes: Int,
)

data class QualityOptionsResult(
    val options: List<QualityOption>,
    val activeIdx: Int,
)

data class QuickPlayResult(
    val title: String,
    val pageUrl: String,
    val imdbId: String = "",
    val imageUrl: String,
    val posterUrl: String,
    val isSeries: Boolean,
    val seasonTitle: String,
    val playlist: List<DownloadItem>,
    val playlistIdx: Int,
    val options: List<QualityOption>,
    val activeIdx: Int,
)

data class HistoryEntry(
    val key: String,
    val pageUrl: String,
    val title: String,
    val imageUrl: String,
    val posterUrl: String,
    val isSeries: Boolean,
    val seasonTitle: String,
    val episodeLabel: String,
    val quality: String,
    val audioKind: String,
    val streamUrl: String,
    val position: Double,
    val duration: Double,
    val updatedAt: Long,
)

data class AppSettings(
    val accentId: String = "midnight_indigo",
    val glowLevel: String = "cinema",
    val subSize: Float = 1.0f,
    val subColor: String = "white",
    val cacheLimitMb: Int = 500,
)

data class CacheStats(
    val usedBytes: Long = 0L,
    val limitBytes: Long = 500L * 1024L * 1024L,
    val limitMb: Int = 500,
    val entryCount: Int = 0,
    val cacheDir: String = "",
)

data class StreamProxyHandle(
    val token: String,
    val localUrl: String,
)

data class UpdateInfo(
    val currentVersion: String,
    val latestVersion: String,
    val title: String,
    val notes: String,
    val releaseUrl: String,
    val downloadUrl: String,
    val assetName: String,
    val assetSize: Long,
    val prerelease: Boolean,
    val updateAvailable: Boolean,
)

data class ExternalSubCue(
    val start: Double,
    val end: Double,
    val text: String,
)

data class OnlineSubResult(
    val id: String,
    val provider: String,
    val language: String,
    val langLabel: String,
    val release: String,
    val downloadUrl: String,
    val isZip: Boolean,
    val season: Int = 0,
    val episode: Int = 0,
    val epMatched: Boolean = false,
)

data class OnlineSubDownload(
    val name: String,
    val cues: List<ExternalSubCue>,
)

private fun JSONArray?.toStringList(): List<String> {
    if (this == null) return emptyList()
    return List(length()) { optString(it) }.filter { it.isNotBlank() }
}

private fun JSONObject.toDownloadItem() = DownloadItem(
    label = optString("Label"),
    quality = optString("Quality"),
    encoder = optString("Encoder"),
    size = optString("Size"),
    url = optString("URL"),
    isFolder = optBoolean("IsFolder"),
    audioKind = optString("AudioKind"),
)

private fun JSONArray?.toDownloadItemList(): List<DownloadItem> {
    if (this == null) return emptyList()
    return List(length()) { getJSONObject(it).toDownloadItem() }
}

private fun JSONObject.toQualityTier() = QualityTier(
    key = optString("Key"),
    label = optString("Label"),
    shortLabel = optString("ShortLabel"),
    quality = optString("Quality"),
    encoder = optString("Encoder"),
    audioKind = optString("AudioKind"),
    resolution = optInt("Resolution"),
    items = optJSONArray("Items").toDownloadItemList(),
)

private fun JSONArray?.toQualityTierList(): List<QualityTier> {
    if (this == null) return emptyList()
    return List(length()) { getJSONObject(it).toQualityTier() }
}

private fun JSONObject.toMediaCard() = MediaCard(
    title = optString("Title"),
    subtitle = optString("Subtitle"),
    url = optString("URL"),
    posterUrl = optString("PosterURL"),
    rating = optString("Rating"),
    year = optString("Year"),
    type = optString("Type"),
    isDubbed = optBoolean("IsDubbed"),
    isHardsub = optBoolean("IsHardsub"),
    genres = optJSONArray("Genres").toStringList(),
)

private fun JSONArray?.toMediaCardList(): List<MediaCard> {
    if (this == null) return emptyList()
    return List(length()) { getJSONObject(it).toMediaCard() }
}

private fun JSONObject.toQualityOption() = QualityOption(
    label = optString("Label"),
    shortLabel = optString("ShortLabel"),
    groupTitle = optString("GroupTitle"),
    audioKind = optString("AudioKind"),
    resolution = optInt("Resolution"),
    item = optJSONObject("Item")?.toDownloadItem() ?: DownloadItem("", "", "", "", "", false, ""),
    playlist = optJSONArray("Playlist").toDownloadItemList(),
    playlistIdx = optInt("PlaylistIdx"),
)

private fun JSONArray?.toQualityOptionList(): List<QualityOption> {
    if (this == null) return emptyList()
    return List(length()) { getJSONObject(it).toQualityOption() }
}

private fun parseHomePage(json: String): HomePage {
    val obj = JSONObject(json)
    val heroArr = obj.optJSONArray("Hero")
    val heroes = if (heroArr == null) emptyList() else List(heroArr.length()) {
        val h = heroArr.getJSONObject(it)
        HeroItem(
            title = h.optString("Title"),
            url = h.optString("URL"),
            bannerUrl = h.optString("BannerURL"),
            year = h.optString("Year"),
            rating = h.optString("Rating"),
        )
    }
    val secArr = obj.optJSONArray("Sections")
    val sections = if (secArr == null) emptyList() else List(secArr.length()) {
        val s = secArr.getJSONObject(it)
        MediaSection(
            id = s.optString("ID"),
            title = s.optString("Title"),
            moreUrl = s.optString("MoreURL"),
            items = s.optJSONArray("Items").toMediaCardList(),
        )
    }
    return HomePage(hero = heroes, sections = sections)
}

private fun parseSearchItems(json: String): List<SearchItem> {
    if (json.isBlank() || json == "null") return emptyList()
    val arr = JSONArray(json)
    return List(arr.length()) {
        val o = arr.getJSONObject(it)
        SearchItem(
            id = o.optString("ID"),
            title = o.optString("Title"),
            titleFa = o.optString("TitleFA"),
            url = o.optString("URL"),
            posterUrl = o.optString("PosterURL"),
            rating = o.optString("Rating"),
            year = o.optString("Year"),
            type = o.optString("Type"),
            metaData = o.optString("MetaData"),
            isDubbed = o.optBoolean("IsDubbed"),
            isHardsub = o.optBoolean("IsHardsub"),
        )
    }
}

private fun JSONObject.toDownloadGroup() = DownloadGroup(
    title = optString("title"),
    kind = optString("kind"),
    tiers = optJSONArray("tiers").toQualityTierList(),
    items = optJSONArray("items").toDownloadItemList(),
)

private fun parseMediaDetail(json: String): MediaDetail {
    val obj = JSONObject(json)
    val castArr = obj.optJSONArray("cast")
    val cast = if (castArr == null) emptyList() else List(castArr.length()) {
        val p = castArr.getJSONObject(it)
        Person(
            name = p.optString("Name"),
            role = p.optString("Role"),
            photoUrl = p.optString("PhotoURL"),
            url = p.optString("URL"),
        )
    }
    val mgArr = obj.optJSONArray("movie_groups")
    val movieGroups = if (mgArr == null) emptyList() else List(mgArr.length()) {
        mgArr.getJSONObject(it).toDownloadGroup()
    }
    val sArr = obj.optJSONArray("seasons")
    val seasons = if (sArr == null) emptyList() else List(sArr.length()) {
        val s = sArr.getJSONObject(it)
        val gArr = s.optJSONArray("groups")
        val groups = if (gArr == null) emptyList() else List(gArr.length()) { gi ->
            gArr.getJSONObject(gi).toDownloadGroup()
        }
        SeasonBlock(
            title = s.optString("title"),
            badge = s.optString("badge"),
            groups = groups,
            directTiers = s.optJSONArray("direct_tiers").toQualityTierList(),
            folderLinks = s.optJSONArray("folder_links").toDownloadItemList(),
        )
    }
    return MediaDetail(
        url = obj.optString("url"),
        title = obj.optString("title"),
        bannerUrl = obj.optString("banner_url"),
        posterUrl = obj.optString("poster_url"),
        rating = obj.optString("rating"),
        imdbId = obj.optString("imdb_id"),
        satisfaction = obj.optString("satisfaction"),
        year = obj.optString("year"),
        runtime = obj.optString("runtime"),
        ageRating = obj.optString("age_rating"),
        country = obj.optString("country"),
        genres = obj.optJSONArray("genres").toStringList(),
        plot = obj.optString("plot"),
        cast = cast,
        isSeries = obj.optBoolean("is_series"),
        isDubbed = obj.optBoolean("is_dubbed"),
        isHardsub = obj.optBoolean("is_hardsub"),
        movieGroups = movieGroups,
        seasons = seasons,
        relatedTitle = obj.optString("related_title"),
        related = obj.optJSONArray("related").toMediaCardList(),
    )
}

private fun parseHistoryList(json: String): List<HistoryEntry> {
    if (json.isBlank() || json == "null") return emptyList()
    val arr = JSONArray(json)
    return List(arr.length()) {
        val o = arr.getJSONObject(it)
        HistoryEntry(
            key = o.optString("key"),
            pageUrl = o.optString("page_url"),
            title = o.optString("title"),
            imageUrl = o.optString("image_url"),
            posterUrl = o.optString("poster_url"),
            isSeries = o.optBoolean("is_series"),
            seasonTitle = o.optString("season_title"),
            episodeLabel = o.optString("episode_label"),
            quality = o.optString("quality"),
            audioKind = o.optString("audio_kind"),
            streamUrl = o.optString("stream_url"),
            position = o.optDouble("position", 0.0),
            duration = o.optDouble("duration", 0.0),
            updatedAt = o.optLong("updated_at", 0L),
        )
    }
}

private fun HistoryEntry.toJsonString(): String {
    return JSONObject().apply {
        put("key", key)
        put("page_url", pageUrl)
        put("title", title)
        put("image_url", imageUrl)
        put("poster_url", posterUrl)
        put("is_series", isSeries)
        if (seasonTitle.isNotEmpty()) put("season_title", seasonTitle)
        if (episodeLabel.isNotEmpty()) put("episode_label", episodeLabel)
        if (quality.isNotEmpty()) put("quality", quality)
        if (audioKind.isNotEmpty()) put("audio_kind", audioKind)
        put("stream_url", streamUrl)
        put("position", position)
        put("duration", duration)
        put("updated_at", updatedAt)
    }.toString()
}

object WatchItCore {
    fun init(dataDir: String, cacheDir: String = "") {
        Mobilecore.init(dataDir)
        if (cacheDir.isNotBlank()) {
            Mobilecore.initCache(cacheDir)
        }
    }

    fun userAgent(): String = Mobilecore.getUserAgent()

    suspend fun fetchHome(forceRefresh: Boolean): HomePage = withContext(Dispatchers.IO) {
        parseHomePage(Mobilecore.fetchHomeJSON(forceRefresh))
    }

    suspend fun search(query: String): List<SearchItem> = withContext(Dispatchers.IO) {
        parseSearchItems(Mobilecore.searchJSON(query))
    }

    suspend fun fetchDetail(pageUrl: String, forceRefresh: Boolean = false): MediaDetail = withContext(Dispatchers.IO) {
        parseMediaDetail(Mobilecore.fetchDetailJSON(pageUrl, forceRefresh))
    }

    suspend fun fetchFolderTiers(dirUrl: String, label: String, audioKind: String): FolderTiersResult =
        withContext(Dispatchers.IO) {
            val obj = JSONObject(Mobilecore.fetchFolderTiersJSON(dirUrl, label, audioKind))
            FolderTiersResult(
                tiers = obj.optJSONArray("tiers").toQualityTierList(),
                totalEpisodes = obj.optInt("total_episodes"),
            )
        }

    suspend fun getQualityOptions(
        pageUrl: String,
        streamUrl: String,
        epLabel: String,
        quality: String,
        audioKind: String,
    ): QualityOptionsResult = withContext(Dispatchers.IO) {
        val obj = JSONObject(Mobilecore.getQualityOptionsJSON(pageUrl, streamUrl, epLabel, quality, audioKind))
        QualityOptionsResult(
            options = obj.optJSONArray("options").toQualityOptionList(),
            activeIdx = obj.optInt("active_idx"),
        )
    }

    suspend fun quickPlay(pageUrl: String): QuickPlayResult = withContext(Dispatchers.IO) {
        val obj = JSONObject(Mobilecore.quickPlayJSON(pageUrl))
        QuickPlayResult(
            title = obj.optString("title"),
            pageUrl = obj.optString("page_url"),
            imdbId = obj.optString("imdb_id"),
            imageUrl = obj.optString("image_url"),
            posterUrl = obj.optString("poster_url"),
            isSeries = obj.optBoolean("is_series"),
            seasonTitle = obj.optString("season_title"),
            playlist = obj.optJSONArray("playlist").toDownloadItemList(),
            playlistIdx = obj.optInt("playlist_idx"),
            options = obj.optJSONArray("options").toQualityOptionList(),
            activeIdx = obj.optInt("active_idx"),
        )
    }

    suspend fun getHistory(): List<HistoryEntry> = withContext(Dispatchers.IO) {
        parseHistoryList(Mobilecore.getHistoryJSON())
    }

    suspend fun upsertHistory(entry: HistoryEntry): List<HistoryEntry> = withContext(Dispatchers.IO) {
        parseHistoryList(Mobilecore.upsertHistoryJSON(entry.toJsonString()))
    }

    suspend fun removeHistory(key: String): List<HistoryEntry> = withContext(Dispatchers.IO) {
        parseHistoryList(Mobilecore.removeHistory(key))
    }

    suspend fun getSettings(): AppSettings = withContext(Dispatchers.IO) {
        val obj = JSONObject(Mobilecore.getSettingsJSON())
        val rawSize = obj.optDouble("sub_size", 1.0).toFloat()
        val safeSize = if (rawSize in 0.70f..1.75f) rawSize else 1.0f
        val rawLimit = obj.optInt("cache_limit_mb", 500)
        val safeLimit = if (rawLimit in 100..10240) rawLimit else 500
        AppSettings(
            accentId = obj.optString("accent_id", "midnight_indigo"),
            glowLevel = obj.optString("glow_level", "cinema"),
            subSize = safeSize,
            subColor = obj.optString("sub_color", "white").ifBlank { "white" },
            cacheLimitMb = safeLimit,
        )
    }

    suspend fun saveSettings(s: AppSettings) = withContext(Dispatchers.IO) {
        Mobilecore.saveSettingsJSON(s.accentId, s.glowLevel)
    }

    suspend fun saveSubtitleSettings(subSize: Float, subColor: String) = withContext(Dispatchers.IO) {
        Mobilecore.saveSubtitleSettingsJSON(subSize.toDouble(), subColor)
    }

    suspend fun saveCacheLimitMb(limitMb: Int) = withContext(Dispatchers.IO) {
        Mobilecore.saveCacheLimitMB(limitMb.toLong())
    }

    suspend fun getCacheStats(): CacheStats = withContext(Dispatchers.IO) {
        val obj = JSONObject(Mobilecore.getCacheStatsJSON())
        CacheStats(
            usedBytes = obj.optLong("used_bytes", 0L),
            limitBytes = obj.optLong("limit_bytes", 500L * 1024L * 1024L),
            limitMb = obj.optInt("limit_mb", 500),
            entryCount = obj.optInt("entry_count", 0),
            cacheDir = obj.optString("cache_dir", ""),
        )
    }

    suspend fun clearMediaCache() = withContext(Dispatchers.IO) {
        Mobilecore.clearMediaCache()
    }

    suspend fun resetSettings(): AppSettings = withContext(Dispatchers.IO) {
        val obj = JSONObject(Mobilecore.resetSettingsJSON())
        AppSettings(
            accentId = obj.optString("accent_id", "midnight_indigo"),
            glowLevel = obj.optString("glow_level", "cinema"),
            subSize = obj.optDouble("sub_size", 1.0).toFloat(),
            subColor = obj.optString("sub_color", "white").ifBlank { "white" },
            cacheLimitMb = obj.optInt("cache_limit_mb", 500),
        )
    }

    suspend fun startStreamProxy(mediaUrl: String): StreamProxyHandle = withContext(Dispatchers.IO) {
        val obj = JSONObject(Mobilecore.startStreamProxy(mediaUrl))
        StreamProxyHandle(
            token = obj.optString("token"),
            localUrl = obj.optString("local_url"),
        )
    }

    fun stopStreamProxy(token: String) {
        if (token.isNotBlank()) {
            Mobilecore.stopStreamProxy(token)
        }
    }

    fun getStreamBufferedFraction(token: String): Float {
        if (token.isBlank()) return 0f
        return Mobilecore.getStreamBufferedFraction(token).toFloat().coerceIn(0f, 1f)
    }

    fun appVersion(): String = Mobilecore.getAppVersion()

    suspend fun checkUpdate(): UpdateInfo = withContext(Dispatchers.IO) {
        val obj = JSONObject(Mobilecore.checkUpdateJSON())
        UpdateInfo(
            currentVersion = obj.optString("current_version"),
            latestVersion = obj.optString("latest_version"),
            title = obj.optString("title"),
            notes = obj.optString("notes"),
            releaseUrl = obj.optString("release_url"),
            downloadUrl = obj.optString("download_url"),
            assetName = obj.optString("asset_name"),
            assetSize = obj.optLong("asset_size", 0L),
            prerelease = obj.optBoolean("prerelease", false),
            updateAvailable = obj.optBoolean("update_available", false),
        )
    }

    suspend fun parseSubtitle(raw: ByteArray): List<ExternalSubCue> = withContext(Dispatchers.IO) {
        val arr = JSONArray(Mobilecore.parseSubtitleJSON(raw))
        List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            ExternalSubCue(
                start = o.optDouble("start", 0.0),
                end = o.optDouble("end", 0.0),
                text = o.optString("text"),
            )
        }
    }

    suspend fun searchOnlineSubtitles(
        imdbId: String,
        title: String,
        year: String,
        epHint: String,
        isSeries: Boolean,
    ): List<OnlineSubResult> = withContext(Dispatchers.IO) {
        val arr = JSONArray(Mobilecore.searchOnlineSubtitlesJSON(imdbId, title, year, epHint, isSeries))
        List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            OnlineSubResult(
                id = o.optString("id"),
                provider = o.optString("provider"),
                language = o.optString("language"),
                langLabel = o.optString("lang_label"),
                release = o.optString("release"),
                downloadUrl = o.optString("download_url"),
                isZip = o.optBoolean("is_zip", false),
                season = o.optInt("season", 0),
                episode = o.optInt("episode", 0),
                epMatched = o.optBoolean("ep_matched", false),
            )
        }
    }

    suspend fun downloadOnlineSubtitle(res: OnlineSubResult): OnlineSubDownload = withContext(Dispatchers.IO) {
        val obj = JSONObject(
            Mobilecore.downloadOnlineSubtitleJSON(
                res.downloadUrl,
                res.release,
                res.isZip,
                res.season.toLong(),
                res.episode.toLong(),
            )
        )
        val arr = obj.optJSONArray("cues")
        val cues = if (arr == null) emptyList() else List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            ExternalSubCue(
                start = o.optDouble("start", 0.0),
                end = o.optDouble("end", 0.0),
                text = o.optString("text"),
            )
        }
        OnlineSubDownload(
            name = obj.optString("name").ifBlank { res.release },
            cues = cues,
        )
    }
}
