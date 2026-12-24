package com.kesry.snowenglish.data.repo

import com.kesry.snowenglish.data.local.MetaDao
import com.kesry.snowenglish.data.local.MetaEntity
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map

/** meta 表键名常量。 */
object MetaKeys {
    const val CONTENT_VERSION = "contentVersion"
    const val GRAMMAR_VERSION = "grammarVersion"
    const val SERVER_VERSION = "serverVersion"
    const val LAST_SYNC_AT = "lastSyncAt"
    const val STREAK = "streak"
    const val LONGEST_STREAK = "longestStreak"
    const val TOTAL_LEARNED = "totalLearned"
    const val MASTERED_COUNT = "masteredCount"
    const val PENDING_DAILY_GOAL = "pendingDailyGoal"
    /** v0.3.0：优先推送（GET /priority）上次成功结果的 JSON 缓存。 */
    const val PRIORITY_CACHE = "priorityCache"
    /** v0.9.1：本地数据归属账号（"<规范化服务器地址>\n<用户名>"，见 [AccountOwner]）；缺失表示尚未绑定。 */
    const val OWNER_ACCOUNT = "ownerAccount"
    /** v0.9.1：上次完整拉取服务端学习进度（GET /progress）成功的时间戳（毫秒）；用于避免每次同步都全量拉取。 */
    const val PROGRESS_PULLED_AT = "progressPulledAt"
}

/** meta 键值表的简单封装（contentVersion、lastSyncAt、streak 等）。 */
class MetaStore(private val dao: MetaDao) {
    suspend fun get(key: String): String? = dao.get(key)

    suspend fun put(key: String, value: String) {
        dao.put(MetaEntity(key = key, value = value))
    }

    suspend fun putInt(key: String, value: Int) = put(key, value.toString())

    suspend fun remove(key: String) = dao.remove(key)

    suspend fun getInt(key: String): Int? = dao.get(key)?.toIntOrNull()

    fun observe(key: String): Flow<String?> = dao.observe(key)

    fun observeInt(key: String): Flow<Int?> = dao.observe(key).map { value -> value?.toIntOrNull() }
}
