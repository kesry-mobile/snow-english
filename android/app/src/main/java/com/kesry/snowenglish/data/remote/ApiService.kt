package com.kesry.snowenglish.data.remote

import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.Path
import retrofit2.http.Query

/**
 * 雪英语服务端接口（相对路径，由 BaseUrlInterceptor 拼接到用户配置的 <server>/api/v1）。
 * 字段定义见 docs/api.md。
 */
interface ApiService {
    @POST("auth/register")
    suspend fun register(@Body body: RegisterRequest): AuthResponse

    @POST("auth/login")
    suspend fun login(@Body body: LoginRequest): AuthResponse

    /** v0.9.1：修改密码（需要 Bearer token）。成功后返回新 token，旧 token 立即失效。 */
    @POST("auth/change-password")
    suspend fun changePassword(@Body body: ChangePasswordRequest): AuthResponse

    @GET("me")
    suspend fun me(): UserDto

    @PATCH("me")
    suspend fun updateMe(@Body body: UpdateMeRequest): UserDto

    @GET("content/manifest")
    suspend fun manifest(): ManifestResponse

    @GET("packs/{code}/words")
    suspend fun packWords(
        @Path("code") code: String,
        @Query("since") since: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 500,
    ): WordsResponse

    @GET("grammar")
    suspend fun grammarList(
        @Query("level") level: String? = null,
        @Query("since") since: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 200,
    ): GrammarListResponse

    @GET("grammar/{id}")
    suspend fun grammarDetail(@Path("id") id: Long): GrammarDetailDto

    @GET("wordbook")
    suspend fun wordbook(
        @Query("status") status: String? = null,
        @Query("since") since: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 200,
    ): WordbookListResponse

    @PATCH("wordbook/{id}")
    suspend fun updateWordbook(@Path("id") id: Long, @Body body: UpdateWordbookRequest): WordbookDto

    @POST("progress/sync")
    suspend fun syncProgress(@Body body: ProgressSyncRequest): ProgressSyncResponse

    /** v0.9.1：拉取服务端学习进度（按 updatedAt, wordId 升序；cursor 分页，limit ≤ 500）。 */
    @GET("progress")
    suspend fun progress(
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 500,
    ): ProgressListResponse

    @POST("checkins")
    suspend fun checkin(@Body body: CheckinRequest): CheckinResponse

    @GET("stats/summary")
    suspend fun statsSummary(): StatsSummaryDto

    /** 当前用户保存内容中包含该词的句子（按时间倒序，最多 limit 条）。 */
    @GET("examples")
    suspend fun examples(
        @Query("word") word: String,
        @Query("limit") limit: Int = 3,
    ): ExamplesResponse

    /** 优先推送：重复出现次数最多的单词与句子（v0.3.0；服务端已过滤 mastered/snoozed/未到期复习词）。 */
    @GET("priority")
    suspend fun priority(@Query("limit") limit: Int = 20): PriorityResponse

    /** 知识资料：已发布的导入列表（v0.9.0；level 可选，cursor 分页）。 */
    @GET("knowledge")
    suspend fun knowledgeList(
        @Query("level") level: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 50,
    ): KnowledgeListResponse

    /** 知识资料句子：按 position 升序，kind 可选 short/long/hard，cursor 分页。 */
    @GET("knowledge/{id}/sentences")
    suspend fun knowledgeSentences(
        @Path("id") id: Long,
        @Query("kind") kind: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 20,
    ): KnowledgeSentencesResponse
}
