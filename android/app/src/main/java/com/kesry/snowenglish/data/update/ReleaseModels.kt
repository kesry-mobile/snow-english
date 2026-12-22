package com.kesry.snowenglish.data.update

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** GitHub Releases API 返回的 release（只声明用到的字段，其余由 ignoreUnknownKeys 忽略）。 */
@Serializable
data class GitHubRelease(
    @SerialName("tag_name") val tagName: String = "",
    val name: String = "",
    @SerialName("html_url") val htmlUrl: String = "",
    val draft: Boolean = false,
    val prerelease: Boolean = false,
    val body: String = "",
    @SerialName("published_at") val publishedAt: String = "",
    val assets: List<GitHubAsset> = emptyList(),
)

@Serializable
data class GitHubAsset(
    val name: String = "",
    @SerialName("browser_download_url") val browserDownloadUrl: String = "",
    val size: Long = 0L,
)

/** 检查更新失败原因。 */
enum class UpdateError {
    /** 网络不可达 / 超时。 */
    NETWORK,

    /** GitHub API 限流（HTTP 403/429）。 */
    RATE_LIMITED,

    /** 没有 android-v* 稳定版发布。 */
    NO_RELEASES,

    /** 其他 HTTP 错误（如 404/500）。 */
    HTTP,

    /** 响应不是合法的 Release 列表 JSON。 */
    PARSE,
}

/** 检查更新结果。 */
sealed interface UpdateCheckResult {
    data class UpdateAvailable(
        val currentVersion: String,
        val latestVersion: String,
        val downloadUrl: String?,
        val releaseUrl: String,
        val notes: String,
        val publishedAt: String,
    ) : UpdateCheckResult {
        val hasApk: Boolean get() = !downloadUrl.isNullOrBlank()
    }

    data class UpToDate(
        val currentVersion: String,
        val latestVersion: String,
        val releaseUrl: String,
    ) : UpdateCheckResult

    data class Failure(
        val error: UpdateError,
        val message: String,
    ) : UpdateCheckResult
}
