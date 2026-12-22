package com.kesry.snowenglish.data.update

import com.kesry.snowenglish.BuildConfig
import com.kesry.snowenglish.domain.update.Semver
import com.kesry.snowenglish.util.AppJson
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.decodeFromString
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.IOException

/** GitHub 仓库发布列表接口（公开仓库，无需鉴权）。 */
const val RELEASES_API_URL: String =
    "https://api.github.com/repos/kesry-mobile/snow-english/releases?per_page=30"

/** 发布页兜底地址（release 缺少 html_url 时使用）。 */
const val RELEASES_PAGE_URL: String = "https://github.com/kesry-mobile/snow-english/releases"

/** HTTP 响应（仅状态码与正文），抽象出来便于单元测试注入假实现。 */
data class UpdateHttpResponse(
    val code: Int,
    val body: String,
)

/** 检查更新用的最小 HTTP 接口。 */
interface UpdateHttpClient {
    suspend fun get(url: String, headers: Map<String, String>): UpdateHttpResponse
}

/** OkHttp 实现：独立于业务 API 客户端，不经过服务器地址改写与鉴权拦截器。 */
class OkHttpUpdateHttpClient(private val client: OkHttpClient) : UpdateHttpClient {
    override suspend fun get(url: String, headers: Map<String, String>): UpdateHttpResponse =
        withContext(Dispatchers.IO) {
            val builder = Request.Builder().url(url).get()
            headers.forEach { (name, value) -> builder.header(name, value) }
            client.newCall(builder.build()).execute().use { response ->
                UpdateHttpResponse(
                    code = response.code,
                    body = response.body?.string().orEmpty(),
                )
            }
        }
}

/**
 * 检查更新：请求 GitHub Releases，筛选 `android-v*` 正式版并按 semver 取最高，
 * 与当前应用版本（默认 BuildConfig.VERSION_NAME）比较，返回可下载的 APK 地址与发布页。
 *
 * 错误分类：网络异常 → NETWORK；403/429 → RATE_LIMITED；404/其他 → HTTP；
 * 没有 Android 正式版 → NO_RELEASES；响应解析失败 → PARSE。
 */
class UpdateChecker(
    private val http: UpdateHttpClient,
    private val currentVersionProvider: () -> String = { BuildConfig.VERSION_NAME },
    private val releasesUrl: String = RELEASES_API_URL,
) {
    suspend fun check(): UpdateCheckResult {
        val currentVersion = currentVersionProvider()
        val response = try {
            http.get(releasesUrl, HEADERS)
        } catch (e: CancellationException) {
            throw e
        } catch (e: IOException) {
            return UpdateCheckResult.Failure(UpdateError.NETWORK, "网络连接失败，请检查网络后重试")
        } catch (e: Exception) {
            return UpdateCheckResult.Failure(UpdateError.NETWORK, "检查更新失败：${e.message ?: "网络异常"}")
        }
        return when (response.code) {
            200 -> evaluate(currentVersion, response.body)
            403, 429 -> UpdateCheckResult.Failure(
                UpdateError.RATE_LIMITED,
                "GitHub 接口请求过于频繁（HTTP ${response.code}），请稍后再试",
            )
            404 -> UpdateCheckResult.Failure(
                UpdateError.HTTP,
                "未找到发布信息（HTTP 404），请确认仓库已公开发布 Release",
            )
            else -> UpdateCheckResult.Failure(UpdateError.HTTP, "检查更新失败（HTTP ${response.code}）")
        }
    }

    private fun evaluate(currentVersion: String, body: String): UpdateCheckResult {
        val releases = try {
            AppJson.instance.decodeFromString<List<GitHubRelease>>(body)
        } catch (e: Exception) {
            return UpdateCheckResult.Failure(UpdateError.PARSE, "解析更新信息失败，请稍后重试")
        }
        val latest = ReleaseSelector.selectLatest(releases)
            ?: return UpdateCheckResult.Failure(UpdateError.NO_RELEASES, "暂无 Android 正式发布版本")
        val latestVersion = ReleaseSelector.versionOf(latest)
            ?: return UpdateCheckResult.Failure(UpdateError.NO_RELEASES, "暂无 Android 正式发布版本")
        val releaseUrl = latest.htmlUrl.trim().ifBlank { RELEASES_PAGE_URL }

        if (!Semver.isNewer(latestVersion, currentVersion)) {
            return UpdateCheckResult.UpToDate(
                currentVersion = currentVersion,
                latestVersion = latestVersion,
                releaseUrl = releaseUrl,
            )
        }
        val apk = ReleaseSelector.findApkAsset(latest)
        return UpdateCheckResult.UpdateAvailable(
            currentVersion = currentVersion,
            latestVersion = latestVersion,
            downloadUrl = apk?.browserDownloadUrl?.trim()?.takeIf { it.isNotEmpty() },
            releaseUrl = releaseUrl,
            notes = latest.body.trim(),
            publishedAt = latest.publishedAt.trim(),
        )
    }

    companion object {
        val HEADERS: Map<String, String> = mapOf(
            "Accept" to "application/vnd.github+json",
            "User-Agent" to "snow-english-android",
            "X-GitHub-Api-Version" to "2022-11-28",
        )
    }
}
