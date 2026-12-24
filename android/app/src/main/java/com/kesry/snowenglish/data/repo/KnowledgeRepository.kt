package com.kesry.snowenglish.data.repo

import com.kesry.snowenglish.data.remote.ApiService
import com.kesry.snowenglish.data.remote.KnowledgeListResponse
import com.kesry.snowenglish.data.remote.KnowledgeSentencesResponse
import com.kesry.snowenglish.data.remote.apiCall
import com.kesry.snowenglish.util.AppResult

/**
 * 知识资料仓库（在线接口，不落 Room）：
 * - GET /knowledge：已发布导入列表（level 可选、cursor 分页）；
 * - GET /knowledge/{id}/sentences：句子列表（kind 可选、cursor 分页）。
 * 资料对应的单词通过 ContentRepository.downloadPack(packCode) 缓存到 Room，离线学习沿用既有词库流程。
 */
class KnowledgeRepository(private val api: ApiService) {
    suspend fun listPublished(
        level: String? = null,
        cursor: String? = null,
        limit: Int = DEFAULT_LIMIT,
    ): AppResult<KnowledgeListResponse> = apiCall {
        api.knowledgeList(
            level = level?.trim()?.takeIf { it.isNotBlank() },
            cursor = cursor?.trim()?.takeIf { it.isNotBlank() },
            limit = limit.coerceIn(1, MAX_LIMIT),
        )
    }

    suspend fun sentences(
        importId: Long,
        kind: String? = null,
        cursor: String? = null,
        limit: Int = DEFAULT_LIMIT,
    ): AppResult<KnowledgeSentencesResponse> = apiCall {
        api.knowledgeSentences(
            id = importId,
            kind = kind?.trim()?.lowercase()?.takeIf { it.isNotBlank() },
            cursor = cursor?.trim()?.takeIf { it.isNotBlank() },
            limit = limit.coerceIn(1, MAX_LIMIT),
        )
    }

    companion object {
        /** 服务端默认 limit（docs/design/knowledge-import.md 第 5 节）。 */
        const val DEFAULT_LIMIT = 50

        /** 服务端分页上限。 */
        const val MAX_LIMIT = 200
    }
}
