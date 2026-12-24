package com.kesry.snowenglish.di

import android.app.Application
import com.kesry.snowenglish.BuildConfig
import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.prefs.UserPrefs
import com.kesry.snowenglish.data.remote.ApiClient
import com.kesry.snowenglish.data.remote.ApiService
import com.kesry.snowenglish.data.remote.AuthInterceptor
import com.kesry.snowenglish.data.remote.BaseUrlInterceptor
import com.kesry.snowenglish.data.remote.TimezoneOffsetInterceptor
import com.kesry.snowenglish.data.repo.AuthRepository
import com.kesry.snowenglish.data.repo.ContentRepository
import com.kesry.snowenglish.data.repo.ExampleRepository
import com.kesry.snowenglish.data.repo.KnowledgeRepository
import com.kesry.snowenglish.data.repo.MetaStore
import com.kesry.snowenglish.data.repo.PriorityRepository
import com.kesry.snowenglish.data.repo.StatsRepository
import com.kesry.snowenglish.data.repo.StudyRepository
import com.kesry.snowenglish.data.repo.WordbookRepository
import com.kesry.snowenglish.data.update.OkHttpUpdateHttpClient
import com.kesry.snowenglish.data.update.UpdateChecker
import com.kesry.snowenglish.sync.SyncManager
import com.kesry.snowenglish.util.TtsManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import java.util.concurrent.TimeUnit

/**
 * 手动依赖注入容器（不使用 Hilt，减少构建复杂度）。
 * 由 SnowApp 创建并持有，随进程生命周期存在。
 */
class AppContainer(app: Application) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    val prefs = UserPrefs(app)
    private val database = AppDatabase.build(app)
    private val meta = MetaStore(database.metaDao())

    /** 401 事件（token 失效）：AppContainer 清除 token，UI 自动回到登录页。 */
    private val unauthorizedEvents = MutableSharedFlow<Unit>(extraBufferCapacity = 8)
    val unauthorized: SharedFlow<Unit> = unauthorizedEvents

    // 在线 TTS 使用独立客户端：不经过服务器地址改写与鉴权拦截器（免费端点不校验 token）
    private val ttsHttpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(6, TimeUnit.SECONDS)
        .readTimeout(15, TimeUnit.SECONDS)
        .callTimeout(20, TimeUnit.SECONDS)
        .build()

    val tts = TtsManager(app, ttsHttpClient)

    // DataStore 读取很快；拦截器运行在 OkHttp 线程，允许 runBlocking 读取最新配置。
    private fun latestPrefs() = runBlocking { prefs.current() }

    private val okHttpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .writeTimeout(30, TimeUnit.SECONDS)
        .addInterceptor(BaseUrlInterceptor { latestPrefs().serverUrl })
        .addInterceptor(
            AuthInterceptor(
                tokenProvider = { latestPrefs().token },
                onUnauthorized = { unauthorizedEvents.tryEmit(Unit) },
            ),
        )
        // v0.9.1：每个请求附带本地时区偏移，服务端按用户的本地日历日计算“今天”/连续打卡
        .addInterceptor(TimezoneOffsetInterceptor())
        .build()

    private val api: ApiService = ApiClient.create(okHttpClient)

    // 检查更新：访问 GitHub Releases 的独立客户端，不经过服务器地址改写与鉴权拦截器
    private val updateHttpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(20, TimeUnit.SECONDS)
        .build()

    val updateChecker = UpdateChecker(
        http = OkHttpUpdateHttpClient(updateHttpClient),
        currentVersionProvider = { BuildConfig.VERSION_NAME },
    )

    val authRepository = AuthRepository(api, prefs, database, meta)
    val contentRepository = ContentRepository(api, database, prefs, meta)
    val studyRepository = StudyRepository(database, prefs, contentRepository)
    val exampleRepository = ExampleRepository(api, database)
    val knowledgeRepository = KnowledgeRepository(api)
    val priorityRepository = PriorityRepository(api, meta)
    val wordbookRepository = WordbookRepository(api, database)
    val statsRepository = StatsRepository(database, meta)
    val syncManager = SyncManager(
        api = api,
        db = database,
        prefs = prefs,
        content = contentRepository,
        wordbook = wordbookRepository,
        stats = statsRepository,
        meta = meta,
    )

    init {
        // TTS 发声方式、音色、语速/音调跟随设置
        scope.launch {
            prefs.prefs.collect { value ->
                tts.rate = value.ttsRate
                tts.pitch = value.ttsPitch
                tts.mode = value.ttsMode
                tts.onlineVoice = value.ttsOnlineVoice
                tts.systemVoiceName = value.ttsSystemVoice
            }
        }
        // 401：清除登录态（保留本地学习数据），UI 观察 token 变化自动回到登录页
        scope.launch {
            unauthorized.collect {
                runCatching { prefs.clearAuth() }
            }
        }
    }
}
