package com.kesry.snowenglish.data.update

import com.kesry.snowenglish.domain.update.Semver

/** 从 GitHub Releases 列表中筛选 Android 稳定版（纯函数，便于单元测试）。 */
object ReleaseSelector {
    const val TAG_PREFIX = "android-v"

    /** 取 Android 发布标签对应的版本号（去掉 android-v 前缀）；非 Android 标签返回 null。 */
    fun versionOf(release: GitHubRelease): String? {
        val tag = release.tagName.trim()
        if (!tag.startsWith(TAG_PREFIX)) return null
        return tag.removePrefix(TAG_PREFIX).trim().takeIf { it.isNotEmpty() }
    }

    /** 是否 Android 正式版：tag 以 android-v 开头、非 draft/prerelease、版本号可解析。 */
    fun isAndroidStable(release: GitHubRelease): Boolean {
        if (release.draft || release.prerelease) return false
        val version = versionOf(release) ?: return false
        return Semver.parse(version) != null
    }

    fun androidStableReleases(releases: List<GitHubRelease>): List<GitHubRelease> =
        releases.filter { isAndroidStable(it) }

    /** 按 semver 取最高版本（与列表顺序无关）；没有符合条件的发布时返回 null。 */
    fun selectLatest(releases: List<GitHubRelease>): GitHubRelease? =
        androidStableReleases(releases).maxByOrNull { release ->
            Semver.parse(versionOf(release)) ?: Semver(0, 0, 0)
        }

    /** 取 release 中第一个 .apk 资源（按资源名或下载地址判断，忽略大小写）。 */
    fun findApkAsset(release: GitHubRelease): GitHubAsset? =
        release.assets.firstOrNull { asset ->
            val url = asset.browserDownloadUrl.trim()
            url.isNotEmpty() && (
                asset.name.trim().endsWith(".apk", ignoreCase = true) ||
                    url.substringBefore('?').endsWith(".apk", ignoreCase = true)
                )
        }
}
