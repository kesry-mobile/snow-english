package com.kesry.snowenglish.data.repo

import com.kesry.snowenglish.data.local.toDomain
import com.kesry.snowenglish.data.remote.ApiService
import com.kesry.snowenglish.data.remote.PriorityResponse
import com.kesry.snowenglish.data.remote.apiCall
import com.kesry.snowenglish.domain.model.PriorityFeed
import com.kesry.snowenglish.util.AppJson
import com.kesry.snowenglish.util.AppResult
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString

/** 优先推送结果的缓存编解码（存于 meta 表 priorityCache，离线时展示上次成功结果）。 */
object PriorityCache {
    fun encode(response: PriorityResponse): String = AppJson.instance.encodeToString(response)

    fun decode(json: String?): PriorityResponse? {
        if (json.isNullOrBlank()) return null
        return runCatching { AppJson.instance.decodeFromString<PriorityResponse>(json) }.getOrNull()
    }
}

/**
 * 优先推送仓库（v0.3.0）：GET /priority?limit=20。
 * 成功时写入 meta 缓存；网络失败/离线时回退上次缓存（无缓存返回空 feed）。
 */
class PriorityRepository(
    private val api: ApiService,
    private val meta: MetaStore,
) {
    /** 网络优先：成功写缓存并返回；失败回退上次缓存（无缓存返回 [PriorityFeed.EMPTY]）。 */
    suspend fun load(limit: Int = DEFAULT_LIMIT): PriorityFeed {
        val safeLimit = limit.coerceIn(1, MAX_LIMIT)
        val result = apiCall { api.priority(limit = safeLimit) }
        return when (result) {
            is AppResult.Success -> {
                meta.put(MetaKeys.PRIORITY_CACHE, PriorityCache.encode(result.data))
                result.data.toDomain()
            }
            is AppResult.Failure -> cached() ?: PriorityFeed.EMPTY
        }
    }

    /** 仅读取本地缓存（无缓存或解析失败返回 null）。 */
    suspend fun cached(): PriorityFeed? = PriorityCache.decode(meta.get(MetaKeys.PRIORITY_CACHE))?.toDomain()

    companion object {
        /** 服务端默认/最大值（docs/api.md：limit 1–50，默认 20）。 */
        const val DEFAULT_LIMIT = 20
        const val MAX_LIMIT = 50
    }
}
