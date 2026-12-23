package com.kesry.snowenglish.util

import android.content.Context
import android.media.AudioAttributes
import android.media.MediaPlayer
import android.media.PlaybackParams
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import android.speech.tts.Voice
import android.util.Log
import okhttp3.Call
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString
import java.io.ByteArrayOutputStream
import java.io.File
import java.util.Locale
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * TTS 封装（v0.6.0：系统 TTS 加固 + 可调音色 + Edge 神经男女声 / 有道 / 百度在线 TTS）。
 *
 * 系统 TTS（沿用 v0.4.0 加固）：
 * - 初始化（TextToSpeech 异步回调）完成前调用 speak 的文本先缓存到 pendingText，就绪后自动播报；
 * - 初始化成功后显式设置 AudioAttributes(USAGE_MEDIA, CONTENT_TYPE_SPEECH)，避免部分机型走通话音量；
 * - 优先使用设置页选中的系统音色；未选中时自动挑最佳英语音色；音色都不可用时按 Locale.US → Locale.ENGLISH 回退；
 * - 设置语速与音调；初始化/语言/播放失败均写 Log，不静默丢弃。
 *
 * 在线 TTS（免费端点，见 [TtsOnline]）：
 * - Edge 音色走 OkHttp WebSocket（speech.config + SSML，二进制帧拼接 MP3），其余音色走 HTTP 下载；
 * - MP3 缓存到 cacheDir/tts（文件名 SHA-256(provider|voice|text)），MediaPlayer 播放；
 * - PlaybackParams 应用语速/音调，机型不支持则忽略；AudioAttributes(USAGE_MEDIA, CONTENT_TYPE_SPEECH)；
 * - 关闭/离线/超时/请求失败/文本超过 200 字符均回退系统 TTS（auto 与 online 都回退，避免无声）；
 * - stop/shutdown 取消下载与播放并释放；缓存按 100 个文件 / 50 MB 上限从旧到新清理。
 */
class TtsManager(
    context: Context,
    httpClient: OkHttpClient? = null,
) {
    private val appContext: Context = context.applicationContext
    private val lock = Any()
    private val mainHandler = Handler(Looper.getMainLooper())
    private val onlineExecutor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "snow-tts-online").apply { isDaemon = true }
    }
    private val cacheDir = File(appContext.cacheDir, CACHE_DIR)
    private val http: OkHttpClient = httpClient ?: OkHttpClient.Builder()
        .connectTimeout(6, TimeUnit.SECONDS)
        .readTimeout(15, TimeUnit.SECONDS)
        .callTimeout(20, TimeUnit.SECONDS)
        .build()

    private var engine: TextToSpeech? = null
    private var initStatus: Int? = null
    private var pendingText: String? = null

    @Volatile
    private var ready: Boolean = false

    @Volatile
    private var released: Boolean = false

    @Volatile
    private var utteranceSeq: Long = 0L

    @Volatile
    private var onlineSeq: Long = 0L

    private var onlineCall: Call? = null
    private var edgeSocket: WebSocket? = null
    private var player: MediaPlayer? = null

    /** 发声方式：auto（在线优先，失败回退系统）/ system / online（失败仍回退系统）。 */
    @Volatile
    var mode: TtsMode = TtsMode.AUTO
        set(value) {
            if (field == value) return
            field = value
            if (value == TtsMode.SYSTEM) cancelOnline()
        }

    /** 在线音色（Edge 神经男女声、有道美音/英音、百度）。 */
    @Volatile
    var onlineVoice: OnlineVoice = OnlineVoice.EDGE_US_FEMALE
        set(value) {
            if (field == value) return
            field = value
            cancelOnline()
        }

    /** 系统音色 voice.name；空串表示自动选择最佳英语音色。 */
    @Volatile
    var systemVoiceName: String = ""
        set(value) {
            val normalized = value.trim()
            if (field == normalized) return
            field = normalized
            applySystemVoice()
        }

    @Volatile
    var rate: Float = TtsPolicy.DEFAULT_RATE
        set(value) {
            field = TtsPolicy.clampRate(value)
            applyRateAndPitch()
        }

    @Volatile
    var pitch: Float = TtsPolicy.DEFAULT_PITCH
        set(value) {
            field = TtsPolicy.clampPitch(value)
            applyRateAndPitch()
        }

    init {
        synchronized(lock) {
            // 回调可能在构造返回前（同步）或返回后（异步）触发：
            // 两种情况都先记录 initStatus，再在引擎实例可用的时序自动完成初始化（幂等）。
            engine = TextToSpeech(appContext) { status ->
                synchronized(lock) { initStatus = status }
                tryApplyInit()
            }
            tryApplyInit()
        }
        // 启动时清理一次在线缓存（上限 100 个文件 / 50 MB）
        onlineExecutor.execute { pruneCache() }
    }

    // ---------------------------------------------------------------- 系统 TTS

    private fun applyRateAndPitch() {
        val tts = synchronized(lock) {
            if (released || !ready) null else engine
        }
        if (tts != null) {
            runCatching {
                tts.setSpeechRate(rate)
                tts.setPitch(pitch)
            }.onFailure { Log.w(TAG, "应用 TTS 语速/音调失败", it) }
        }
        applyOnlinePlaybackParams()
    }

    /** 播放中修改语速/音调时同步到在线播放（机型不支持 PlaybackParams 则忽略）。 */
    private fun applyOnlinePlaybackParams() {
        val snapshotRate = rate
        val snapshotPitch = pitch
        mainHandler.post {
            val active = synchronized(lock) { player } ?: return@post
            runCatching {
                active.playbackParams = PlaybackParams().setSpeed(snapshotRate).setPitch(snapshotPitch)
            }.onFailure { Log.w(TAG, "在线 TTS 播放器不支持语速/音调，忽略", it) }
        }
    }

    private fun tryApplyInit() {
        synchronized(lock) {
            if (released || ready) return
            val status = initStatus ?: return
            val tts = engine ?: return
            if (status != TextToSpeech.SUCCESS) {
                Log.w(TAG, "TTS 初始化失败（status=$status），请确认系统已安装并启用 TTS 引擎")
                return
            }
            configure(tts)
            ready = true
            val pending = pendingText
            pendingText = null
            if (pending != null) {
                Log.i(TAG, "TTS 就绪，播放初始化前缓存的文本（length=${pending.length}）")
                speakNow(tts, pending)
            }
        }
    }

    private fun configure(tts: TextToSpeech) {
        runCatching {
            tts.setAudioAttributes(AUDIO_ATTRIBUTES)
        }.onFailure { Log.w(TAG, "设置 TTS AudioAttributes 失败", it) }

        // 音色：显式选中的系统音色优先，否则自动挑选最佳英语音色
        val voices = runCatching { tts.voices }.getOrNull().orEmpty().mapNotNull { it.toOption() }
        val chosen = TtsPolicy.pickBestEnglishVoice(voices, systemVoiceName)
        var voiceApplied = false
        if (chosen != null) {
            val voice = runCatching { tts.voices }.getOrNull()?.firstOrNull { it.name == chosen.name }
            if (voice != null) {
                voiceApplied = runCatching { tts.voice = voice }.isSuccess
                if (voiceApplied) {
                    Log.i(TAG, "使用系统音色：${chosen.name}（locale=${chosen.localeLabel}）")
                } else {
                    Log.w(TAG, "设置系统音色失败：${chosen.name}，回退默认语言")
                }
            }
        }
        if (!voiceApplied) {
            val selected = applyLanguage(tts)
            Log.i(TAG, "TTS 使用默认语言（locale=${selected?.toLanguageTag() ?: "default"}）")
        }

        runCatching {
            tts.setSpeechRate(rate)
            tts.setPitch(pitch)
        }.onFailure { Log.w(TAG, "设置 TTS 语速/音调失败", it) }
        Log.i(TAG, "TTS 就绪（voice=${systemVoiceName.ifBlank { "auto" }}, rate=$rate, pitch=$pitch）")
    }

    /** 语言回退：Locale.US → Locale.ENGLISH → 引擎默认。返回最终使用的 Locale。 */
    private fun applyLanguage(tts: TextToSpeech): Locale? {
        val usResult = runCatching { tts.setLanguage(Locale.US) }.getOrElse { error ->
            Log.w(TAG, "setLanguage(Locale.US) 异常", error)
            TtsPolicy.LANG_NOT_SUPPORTED
        }
        if (!TtsPolicy.needsLanguageFallback(usResult)) return Locale.US
        Log.w(TAG, "Locale.US 不可用（result=$usResult），回退 Locale.ENGLISH")
        val englishResult = runCatching { tts.setLanguage(Locale.ENGLISH) }.getOrElse { error ->
            Log.w(TAG, "setLanguage(Locale.ENGLISH) 异常", error)
            TtsPolicy.LANG_NOT_SUPPORTED
        }
        if (TtsPolicy.needsLanguageFallback(englishResult)) {
            Log.w(TAG, "Locale.ENGLISH 不可用（result=$englishResult），沿用引擎默认语言")
            return null
        }
        return Locale.ENGLISH
    }

    /** 设置页系统音色变更后立即应用（引擎未就绪时留待 configure 处理）。 */
    private fun applySystemVoice() {
        synchronized(lock) {
            if (released || !ready) return
            val tts = engine ?: return
            val voices = runCatching { tts.voices }.getOrNull().orEmpty().mapNotNull { it.toOption() }
            val chosen = TtsPolicy.pickBestEnglishVoice(voices, systemVoiceName) ?: return
            val voice = runCatching { tts.voices }.getOrNull()?.firstOrNull { it.name == chosen.name } ?: return
            runCatching { tts.voice = voice }
                .onSuccess { Log.i(TAG, "系统音色已切换：${chosen.name}（locale=${chosen.localeLabel}）") }
                .onFailure { Log.w(TAG, "切换系统音色失败：${chosen.name}", it) }
            runCatching {
                tts.setSpeechRate(rate)
                tts.setPitch(pitch)
            }.onFailure { Log.w(TAG, "设置 TTS 语速/音调失败", it) }
        }
    }

    private fun Voice.toOption(): SystemVoiceOption? {
        val voiceName = name ?: return null
        val tag = locale?.toLanguageTag() ?: return null
        return SystemVoiceOption(
            name = voiceName,
            localeTag = tag,
            quality = quality,
            latency = latency,
        )
    }

    /**
     * 可选英语系统音色列表（设置页弹窗使用）。引擎未就绪或无英语音色时返回空列表。
     * 每次调用都重新读取引擎音色，因此设置页“刷新”即调用本方法。
     */
    fun availableSystemVoices(): List<SystemVoiceOption> {
        val tts = synchronized(lock) {
            if (released || !ready) null else engine
        } ?: return emptyList()
        return runCatching { tts.voices }.getOrNull().orEmpty()
            .mapNotNull { it.toOption() }
            .filter { it.localeTag.replace('_', '-').lowercase().startsWith("en") }
            .distinctBy { it.name }
            .sortedWith(
                compareByDescending<SystemVoiceOption> { it.quality }
                    .thenBy { it.latency }
                    .thenBy { it.name },
            )
    }

    /** 朗读文本：按设置选择在线或系统引擎，在线失败自动回退系统；空文本忽略。 */
    fun speak(text: String) {
        val value = TtsPolicy.sanitize(text) ?: return
        synchronized(lock) { if (released) return }
        if (TtsOnline.shouldUseOnline(mode, isOnline(), value.length)) {
            speakOnline(value)
        } else {
            speakSystem(value)
        }
    }

    /** 系统 TTS 朗读：引擎未就绪时缓存最新文本，就绪后自动播报。 */
    private fun speakSystem(value: String) {
        cancelOnline()
        synchronized(lock) {
            if (released) return
            if (!ready) {
                // 初始化回调完成前不丢弃请求：缓存待朗读文本
                pendingText = value
                Log.i(TAG, "TTS 尚未就绪，缓存待朗读文本（length=${value.length}）")
                return
            }
            val tts = engine ?: return
            speakNow(tts, value)
        }
    }

    private fun speakNow(tts: TextToSpeech, value: String) {
        runCatching {
            tts.setSpeechRate(rate)
            tts.setPitch(pitch)
        }.onFailure { Log.w(TAG, "设置 TTS 语速/音调失败", it) }
        val seq = ++utteranceSeq
        val result = runCatching {
            tts.speak(value, TextToSpeech.QUEUE_FLUSH, null, "snow-$seq")
        }.getOrElse { error ->
            Log.w(TAG, "TTS 播放异常：${value.take(30)}", error)
            TextToSpeech.ERROR
        }
        if (result != TextToSpeech.SUCCESS) {
            Log.w(TAG, "TTS 播放失败（result=$result）：${value.take(30)}")
        }
    }

    // ---------------------------------------------------------------- 在线 TTS

    private fun speakOnline(value: String) {
        val voice = onlineVoice
        val seq = synchronized(lock) {
            if (released) return
            ++onlineSeq
        }
        // 先停掉系统朗读与上一次在线播放，避免重叠
        cancelDownload()
        releasePlayerAsync()
        runCatching { engine?.stop() }.onFailure { Log.w(TAG, "TTS stop 失败", it) }
        synchronized(lock) { pendingText = null }

        val target = cacheFileFor(voice, value)
        val snapshotRate = rate
        val snapshotPitch = pitch
        onlineExecutor.execute {
            val file = if (target.isFile && target.length() > 0L) {
                Log.i(TAG, "在线 TTS 命中缓存：${target.name}")
                target
            } else {
                download(voice, value, target)
            }
            if (!isOnlineCurrent(seq)) return@execute
            if (file == null) {
                mainHandler.post {
                    if (isOnlineCurrent(seq)) fallbackToSystem(seq, value, "下载失败")
                }
                return@execute
            }
            mainHandler.post {
                if (!isOnlineCurrent(seq)) return@post
                playCachedFile(file, value, snapshotRate, snapshotPitch, seq)
            }
        }
    }

    /** 下载在线 TTS 音频；失败返回 null（由调用方回退系统 TTS）。Edge 走 WebSocket，其余走 HTTP。 */
    private fun download(voice: OnlineVoice, text: String, target: File): File? =
        if (voice.isEdge) downloadEdge(voice, text, target) else downloadHttp(voice, text, target)

    /**
     * Edge 神经语音合成（OkHttp WebSocket）：
     * 连接后发送 speech.config 与 SSML；二进制帧 Path:audio 的 payload 累加为 MP3，
     * Path:turn.end（二进制或文本帧）表示完成；15s 超时或失败返回 null 由调用方回退系统。
     */
    private fun downloadEdge(voice: OnlineVoice, text: String, target: File): File? {
        val nowSeconds = System.currentTimeMillis() / 1000L
        // OkHttp 的 HttpUrl 只接受 http/https；WebSocket 握手使用 https:// 请求头升级。
        val rawUrl = TtsOnline.edgeWssUrl(voice, nowSeconds).replaceFirst("wss://", "https://")
        val request = runCatching {
            Request.Builder()
                .url(rawUrl)
                .header("Origin", TtsOnline.EDGE_ORIGIN)
                .header("Pragma", "no-cache")
                .header("Cache-Control", "no-cache")
                .header("User-Agent", TtsOnline.EDGE_USER_AGENT)
                .header("Accept-Language", "en-US,en;q=0.9")
                .build()
        }.getOrElse { error ->
            Log.w(TAG, "Edge TTS URL 无效：$rawUrl", error)
            return null
        }
        val audio = ByteArrayOutputStream()
        val finished = AtomicBoolean(false)
        val done = CountDownLatch(1)
        val requestId = TtsOnline.edgeRequestId()
        val listener = object : WebSocketListener() {
            override fun onOpen(webSocket: WebSocket, response: Response) {
                if (released) {
                    runCatching { webSocket.cancel() }
                    done.countDown()
                    return
                }
                val sent = runCatching {
                    webSocket.send(TtsOnline.edgeSpeechConfigFrame(nowSeconds)) &&
                        webSocket.send(TtsOnline.edgeSsmlFrame(requestId, voice, text, nowSeconds))
                }.getOrDefault(false)
                if (!sent) {
                    Log.w(TAG, "Edge TTS 发送合成请求失败")
                    done.countDown()
                }
            }

            override fun onMessage(webSocket: WebSocket, text: String) {
                if (text.contains("Path:turn.end")) {
                    finished.set(true)
                    done.countDown()
                }
            }

            override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
                val frame = TtsOnline.parseEdgeFrame(bytes.toByteArray()) ?: return
                when {
                    frame.path.equals("audio", ignoreCase = true) -> synchronized(audio) {
                        if (audio.size().toLong() + frame.payload.size > TtsOnline.MAX_AUDIO_BYTES) {
                            Log.w(TAG, "Edge TTS 音频超过上限，回退系统")
                            done.countDown()
                        } else {
                            audio.write(frame.payload)
                        }
                    }

                    frame.path.equals("turn.end", ignoreCase = true) -> {
                        finished.set(true)
                        done.countDown()
                    }
                }
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                Log.w(TAG, "Edge TTS WebSocket 失败：${t.message ?: t.javaClass.simpleName}")
                done.countDown()
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                done.countDown()
            }
        }
        val socket = runCatching { http.newWebSocket(request, listener) }.getOrElse { error ->
            Log.w(TAG, "Edge TTS 建立 WebSocket 失败", error)
            return null
        }
        synchronized(lock) {
            if (released) {
                runCatching { socket.cancel() }
                return null
            }
            edgeSocket = socket
        }
        val completed = runCatching {
            done.await(TtsOnline.EDGE_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        }.getOrDefault(false)
        synchronized(lock) { if (edgeSocket === socket) edgeSocket = null }
        if (!completed) {
            Log.w(TAG, "Edge TTS 合成超时（${TtsOnline.EDGE_TIMEOUT_MS}ms），回退系统")
            runCatching { socket.cancel() }
            return null
        }
        runCatching { socket.close(1000, "done") }
        if (!finished.get()) {
            Log.w(TAG, "Edge TTS 未收到 Path:turn.end，回退系统")
            return null
        }
        val bytes = synchronized(audio) { audio.toByteArray() }
        if (bytes.isEmpty()) {
            Log.w(TAG, "Edge TTS 音频为空，回退系统")
            return null
        }
        return writeAudioFile(target, bytes)
    }

    /** 有道/百度 HTTP 音源下载。 */
    private fun downloadHttp(voice: OnlineVoice, text: String, target: File): File? {
        val rawUrl = TtsOnline.buildUrl(voice, text)
        val url = rawUrl.toHttpUrlOrNull() ?: run {
            Log.w(TAG, "在线 TTS URL 无效：$rawUrl")
            return null
        }
        val request = Request.Builder()
            .url(url)
            .header("User-Agent", TtsOnline.userAgent())
            .get()
            .build()
        val call = http.newCall(request)
        synchronized(lock) {
            if (released) {
                call.cancel()
                return null
            }
            onlineCall = call
        }
        var response: Response? = null
        val temp = File(target.parentFile, "${target.name}.tmp")
        try {
            val result = call.execute()
            response = result
            if (!result.isSuccessful) {
                Log.w(TAG, "在线 TTS 请求失败：HTTP ${result.code}（voice=${voice.wire}）")
                return null
            }
            val body = result.body ?: return null
            val declaredLength = body.contentLength()
            if (declaredLength > TtsOnline.MAX_AUDIO_BYTES) {
                Log.w(TAG, "在线 TTS 响应过大（${declaredLength} 字节），回退系统")
                return null
            }
            val contentType = body.contentType()?.toString().orEmpty().lowercase(Locale.US)
            // 免费端点失败时可能返回 HTML/JSON 错误页，不能当音频播放
            if (contentType.startsWith("text/") || contentType.contains("html") || contentType.contains("json")) {
                Log.w(TAG, "在线 TTS 返回非音频内容（${contentType.ifBlank { "unknown" }}），回退系统")
                return null
            }
            val parent = target.parentFile
            if (parent != null && !parent.isDirectory && !parent.mkdirs()) {
                Log.w(TAG, "在线 TTS 缓存目录不可用：${parent.absolutePath}")
                return null
            }
            body.byteStream().use { input ->
                temp.outputStream().use { output -> input.copyTo(output) }
            }
            if (temp.length() <= 0L) {
                temp.delete()
                Log.w(TAG, "在线 TTS 下载内容为空，回退系统")
                return null
            }
            if (target.exists()) target.delete()
            if (!temp.renameTo(target)) {
                temp.copyTo(target, overwrite = true)
                temp.delete()
            }
            pruneCache()
            Log.i(TAG, "在线 TTS 已缓存：${target.name}（${target.length()} 字节）")
            return target
        } catch (error: Exception) {
            temp.delete()
            if (!released) {
                Log.w(TAG, "在线 TTS 下载失败（voice=${voice.wire}）：${error.message ?: error.javaClass.simpleName}")
            }
            return null
        } finally {
            runCatching { response?.close() }
            synchronized(lock) {
                if (onlineCall === call) onlineCall = null
            }
        }
    }

    /** 把已合成的音频字节写入缓存文件（先写 .tmp 再改名，避免半截文件被播放）。 */
    private fun writeAudioFile(target: File, bytes: ByteArray): File? {
        if (bytes.isEmpty()) return null
        if (bytes.size > TtsOnline.MAX_AUDIO_BYTES) {
            Log.w(TAG, "Edge TTS 音频过大（${bytes.size} 字节），回退系统")
            return null
        }
        val parent = target.parentFile
        if (parent != null && !parent.isDirectory && !parent.mkdirs()) {
            Log.w(TAG, "在线 TTS 缓存目录不可用：${parent.absolutePath}")
            return null
        }
        val temp = File(target.parentFile, "${target.name}.tmp")
        return try {
            temp.writeBytes(bytes)
            if (temp.length() <= 0L) {
                temp.delete()
                Log.w(TAG, "Edge TTS 下载内容为空，回退系统")
                null
            } else {
                if (target.exists()) target.delete()
                if (!temp.renameTo(target)) {
                    temp.copyTo(target, overwrite = true)
                    temp.delete()
                }
                pruneCache()
                Log.i(TAG, "Edge TTS 已缓存：${target.name}（${target.length()} 字节）")
                target
            }
        } catch (error: Exception) {
            temp.delete()
            Log.w(TAG, "Edge TTS 写入缓存失败", error)
            null
        }
    }

    /** 在主线程播放已缓存的 MP3，并应用语速/音调。 */
    private fun playCachedFile(file: File, text: String, rate: Float, pitch: Float, seq: Long) {
        releasePlayer()
        val mediaPlayer = MediaPlayer()
        runCatching {
            mediaPlayer.setAudioAttributes(AUDIO_ATTRIBUTES)
            mediaPlayer.setDataSource(file.absolutePath)
            mediaPlayer.setOnPreparedListener { mp ->
                if (!isOnlineCurrent(seq)) {
                    releasePlayerInstance(mp)
                    return@setOnPreparedListener
                }
                runCatching {
                    mp.playbackParams = PlaybackParams().setSpeed(rate).setPitch(pitch)
                }.onFailure { Log.w(TAG, "在线 TTS 播放器不支持语速/音调，忽略", it) }
                runCatching { mp.start() }.onFailure { error ->
                    Log.w(TAG, "在线 TTS 播放失败", error)
                    fallbackToSystem(seq, text, "播放失败")
                }
            }
            mediaPlayer.setOnCompletionListener { mp ->
                synchronized(lock) { if (player === mp) player = null }
                releasePlayerInstance(mp)
            }
            mediaPlayer.setOnErrorListener { mp, what, extra ->
                Log.w(TAG, "在线 TTS 播放错误（what=$what, extra=$extra）")
                synchronized(lock) { if (player === mp) player = null }
                releasePlayerInstance(mp)
                fallbackToSystem(seq, text, "播放错误")
                true
            }
            synchronized(lock) { player = mediaPlayer }
            mediaPlayer.prepareAsync()
        }.onFailure { error ->
            Log.w(TAG, "在线 TTS 初始化播放器失败", error)
            synchronized(lock) { if (player === mediaPlayer) player = null }
            releasePlayerInstance(mediaPlayer)
            fallbackToSystem(seq, text, "播放器初始化失败")
        }
    }

    private fun fallbackToSystem(seq: Long, text: String, reason: String) {
        if (!isOnlineCurrent(seq)) return
        if (!TtsOnline.shouldFallbackToSystem(mode)) return
        Log.w(TAG, "在线 TTS 不可用（$reason），回退系统 TTS")
        synchronized(lock) { ++onlineSeq }
        cancelDownload()
        releasePlayerAsync()
        speakSystem(text)
    }

    /** 取消在线播放/下载，并使进行中的回调失效。 */
    private fun cancelOnline() {
        synchronized(lock) { ++onlineSeq }
        cancelDownload()
        releasePlayerAsync()
    }

    private fun cancelDownload() {
        val call = synchronized(lock) { onlineCall.also { onlineCall = null } }
        val socket = synchronized(lock) { edgeSocket.also { edgeSocket = null } }
        runCatching { call?.cancel() }
        runCatching { socket?.cancel() }
    }

    private fun isOnlineCurrent(seq: Long): Boolean =
        synchronized(lock) { seq == onlineSeq && !released }

    private fun cacheFileFor(voice: OnlineVoice, text: String): File =
        File(cacheDir, "${TtsOnline.cacheKey(voice, text)}.mp3")

    /** 缓存清理：超过 100 个文件或 50 MB 时从最旧的文件开始删除。 */
    private fun pruneCache() {
        val entries = runCatching {
            cacheDir.listFiles()
                ?.filter { it.isFile && it.extension == "mp3" }
                ?.map { TtsOnline.CacheEntry(it.name, it.length(), it.lastModified()) }
        }.getOrNull() ?: return
        val evictions = TtsOnline.selectEvictions(entries)
        if (evictions.isEmpty()) return
        evictions.forEach { name ->
            runCatching { File(cacheDir, name).delete() }
        }
        Log.i(TAG, "在线 TTS 缓存清理 ${evictions.size} 个文件")
    }

    private fun isOnline(): Boolean = runCatching {
        val manager = appContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
            ?: return@runCatching true
        val network = manager.activeNetwork ?: return@runCatching false
        val capabilities = manager.getNetworkCapabilities(network) ?: return@runCatching false
        capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
    }.getOrDefault(true)

    // ---------------------------------------------------------------- 播放器与生命周期

    private fun releasePlayer() {
        val active = synchronized(lock) { player.also { player = null } } ?: return
        releasePlayerInstance(active)
    }

    private fun releasePlayerAsync() {
        val active = synchronized(lock) { player.also { player = null } } ?: return
        if (Looper.myLooper() == Looper.getMainLooper()) {
            releasePlayerInstance(active)
        } else {
            mainHandler.post { releasePlayerInstance(active) }
        }
    }

    private fun releasePlayerInstance(mediaPlayer: MediaPlayer) {
        runCatching { mediaPlayer.stop() }.onFailure { /* 未 prepare 时 stop 会抛异常，忽略 */ }
        runCatching { mediaPlayer.release() }
            .onFailure { Log.w(TAG, "释放在线 TTS 播放器失败", it) }
    }

    fun stop() {
        synchronized(lock) {
            pendingText = null
            ++onlineSeq
        }
        runCatching { engine?.stop() }.onFailure { Log.w(TAG, "TTS stop 失败", it) }
        cancelDownload()
        releasePlayerAsync()
    }

    fun shutdown() {
        synchronized(lock) {
            released = true
            ready = false
            pendingText = null
            initStatus = null
            ++onlineSeq
            engine?.let { tts ->
                runCatching { tts.stop() }.onFailure { Log.w(TAG, "TTS stop 失败", it) }
                runCatching { tts.shutdown() }.onFailure { Log.w(TAG, "TTS shutdown 失败", it) }
            }
            engine = null
        }
        cancelDownload()
        releasePlayerAsync()
        onlineExecutor.shutdownNow()
    }

    private companion object {
        const val TAG = "TtsManager"
        const val CACHE_DIR = "tts"

        val AUDIO_ATTRIBUTES: AudioAttributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
            .build()
    }
}
