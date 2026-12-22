package com.kesry.snowenglish

import com.kesry.snowenglish.data.update.GitHubAsset
import com.kesry.snowenglish.data.update.GitHubRelease
import com.kesry.snowenglish.data.update.ReleaseSelector
import com.kesry.snowenglish.util.AppJson
import kotlinx.serialization.decodeFromString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** GitHub Releases 解析与 Android 稳定版筛选。 */
class ReleaseSelectorTest {
    private fun release(
        tag: String,
        draft: Boolean = false,
        prerelease: Boolean = false,
        assets: List<GitHubAsset> = emptyList(),
        htmlUrl: String = "https://github.com/kesry-mobile/snow-english/releases/tag/$tag",
    ) = GitHubRelease(tagName = tag, htmlUrl = htmlUrl, draft = draft, prerelease = prerelease, assets = assets)

    private fun apk(
        name: String = "snow-english-android-0.1.2-debug.apk",
        url: String = "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.2/$name",
    ) = GitHubAsset(name = name, browserDownloadUrl = url)

    @Test
    fun versionOf_stripsAndroidPrefix() {
        assertEquals("0.1.2", ReleaseSelector.versionOf(release("android-v0.1.2")))
        assertEquals("1.0.0", ReleaseSelector.versionOf(release("android-v1.0.0")))
        assertNull(ReleaseSelector.versionOf(release("server-v0.1.2")))
        assertNull(ReleaseSelector.versionOf(release("extension-v0.1.2")))
        assertNull(ReleaseSelector.versionOf(release("android-v")))
        assertNull(ReleaseSelector.versionOf(release("android-0.1.2")))
    }

    @Test
    fun isAndroidStable_requiresStableAndroidTagWithValidSemver() {
        assertTrue(ReleaseSelector.isAndroidStable(release("android-v0.1.2")))
        assertFalse(ReleaseSelector.isAndroidStable(release("android-v0.1.2", draft = true)))
        assertFalse(ReleaseSelector.isAndroidStable(release("android-v0.1.2", prerelease = true)))
        assertFalse(ReleaseSelector.isAndroidStable(release("server-v0.1.2")))
        assertFalse(ReleaseSelector.isAndroidStable(release("android-v0.1")))
        assertFalse(ReleaseSelector.isAndroidStable(release("android-v0.1.2-beta")))
        assertFalse(ReleaseSelector.isAndroidStable(release("android-vabc")))
    }

    @Test
    fun selectLatest_picksHighestSemverRegardlessOfListOrder() {
        val releases = listOf(
            release("android-v0.1.1"),
            release("android-v0.1.10"),
            release("android-v0.1.2"),
            release("android-v0.2.0", prerelease = true),
            release("android-v0.3.0", draft = true),
            release("server-v9.9.9"),
        )
        val latest = ReleaseSelector.selectLatest(releases)
        assertNotNull(latest)
        // 数值比较：0.1.10 > 0.1.2（按字符串比较会选错）
        assertEquals("android-v0.1.10", latest?.tagName)
        assertEquals("0.1.10", ReleaseSelector.versionOf(latest!!))
    }

    @Test
    fun selectLatest_comparesMajorMinorPatchNumerically() {
        val releases = listOf(
            release("android-v0.1.2"),
            release("android-v0.1.10"),
            release("android-v0.9.0"),
            release("android-v0.10.0"),
        )
        assertEquals("0.10.0", ReleaseSelector.versionOf(ReleaseSelector.selectLatest(releases)!!))
    }

    @Test
    fun selectLatest_returnsNullWhenNoAndroidStableRelease() {
        assertNull(ReleaseSelector.selectLatest(emptyList()))
        assertNull(
            ReleaseSelector.selectLatest(
                listOf(
                    release("server-v0.1.0"),
                    release("android-v0.2.0", prerelease = true),
                    release("android-v0.3.0", draft = true),
                    release("android-vbad"),
                ),
            ),
        )
    }

    @Test
    fun findApkAsset_picksFirstApkAsset() {
        val apkAsset = apk()
        val release = release(
            "android-v0.1.2",
            assets = listOf(
                GitHubAsset(name = "notes.txt", browserDownloadUrl = "https://example.com/notes.txt"),
                apkAsset,
                GitHubAsset(name = "other.apk", browserDownloadUrl = "https://example.com/other.apk"),
            ),
        )
        assertEquals(apkAsset, ReleaseSelector.findApkAsset(release))
    }

    @Test
    fun findApkAsset_matchesCaseInsensitiveAndUrlFallback() {
        val byName = release("android-v0.1.2", assets = listOf(apk(name = "SnowEnglish-0.1.2.APK", url = "https://example.com/download/123")))
        assertEquals("SnowEnglish-0.1.2.APK", ReleaseSelector.findApkAsset(byName)?.name)

        val byUrl = release("android-v0.1.2", assets = listOf(GitHubAsset(name = "download", browserDownloadUrl = "https://example.com/app.apk?token=abc")))
        assertEquals("download", ReleaseSelector.findApkAsset(byUrl)?.name)
    }

    @Test
    fun findApkAsset_returnsNullWhenNoUsableApkAsset() {
        assertNull(ReleaseSelector.findApkAsset(release("android-v0.1.2")))
        assertNull(
            ReleaseSelector.findApkAsset(
                release(
                    "android-v0.1.2",
                    assets = listOf(
                        GitHubAsset(name = "notes.txt", browserDownloadUrl = "https://example.com/notes.txt"),
                        GitHubAsset(name = "app.apk", browserDownloadUrl = ""),
                        GitHubAsset(name = "source.zip", browserDownloadUrl = "https://example.com/source.zip"),
                    ),
                ),
            ),
        )
    }

    @Test
    fun sampleGitHubJson_parsesFiltersAndFindsApk() {
        val releases = AppJson.instance.decodeFromString<List<GitHubRelease>>(SAMPLE_RELEASES_JSON)
        assertEquals(5, releases.size)

        val latest = ReleaseSelector.selectLatest(releases)
        assertNotNull(latest)
        assertEquals("android-v0.1.2", latest!!.tagName)
        assertEquals("0.1.2", ReleaseSelector.versionOf(latest))
        assertEquals("Android v0.1.2", latest.name)
        assertEquals("https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.1.2", latest.htmlUrl)
        assertTrue(latest.body.contains("支持检查更新"))
        assertEquals("2026-12-22T06:00:00Z", latest.publishedAt)
        assertFalse(latest.draft)
        assertFalse(latest.prerelease)

        val apk = ReleaseSelector.findApkAsset(latest)
        assertNotNull(apk)
        assertEquals("snow-english-android-0.1.2-debug.apk", apk!!.name)
        assertEquals(
            "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.2/snow-english-android-0.1.2-debug.apk",
            apk.browserDownloadUrl,
        )

        // 预发布/草稿/其他组件版本不参与筛选（保留原始列表顺序）
        assertEquals(listOf("android-v0.1.1", "android-v0.1.2"), ReleaseSelector.androidStableReleases(releases).map { it.tagName })
    }

    @Test
    fun sampleGitHubJson_toleratesNullOptionalFieldsAndUnknownKeys() {
        val json = """
            [
              {
                "id": 123456, "node_id": "RE_kwDO", "url": "https://api.github.com/repos/kesry-mobile/snow-english/releases/1",
                "tag_name": "android-v0.1.2", "name": null, "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.1.2",
                "draft": false, "prerelease": false, "body": null, "published_at": null,
                "author": { "login": "github-actions[bot]", "id": 41898282 },
                "assets": null
              }
            ]
        """.trimIndent()
        val releases = AppJson.instance.decodeFromString<List<GitHubRelease>>(json)
        assertEquals(1, releases.size)
        val release = releases[0]
        assertEquals("android-v0.1.2", release.tagName)
        assertEquals("", release.name)
        assertEquals("", release.body)
        assertEquals("", release.publishedAt)
        assertTrue(release.assets.isEmpty())
        assertNull(ReleaseSelector.findApkAsset(release))
    }

    private companion object {
        val SAMPLE_RELEASES_JSON = """
            [
              {
                "tag_name": "server-v0.3.0",
                "name": "Server v0.3.0",
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/server-v0.3.0",
                "draft": false,
                "prerelease": false,
                "assets": []
              },
              {
                "tag_name": "android-v0.1.1",
                "name": null,
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.1.1",
                "draft": false,
                "prerelease": false,
                "body": null,
                "published_at": null,
                "assets": [
                  {
                    "name": "snow-english-android-0.1.1-debug.apk",
                    "browser_download_url": "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.1/snow-english-android-0.1.1-debug.apk",
                    "size": 18900000
                  }
                ]
              },
              {
                "tag_name": "android-v0.1.2",
                "name": "Android v0.1.2",
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.1.2",
                "draft": false,
                "prerelease": false,
                "body": "## 更新内容\n- 支持检查更新",
                "published_at": "2026-12-22T06:00:00Z",
                "assets": [
                  {
                    "name": "notes.txt",
                    "browser_download_url": "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.2/notes.txt",
                    "size": 10
                  },
                  {
                    "name": "snow-english-android-0.1.2-debug.apk",
                    "browser_download_url": "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.2/snow-english-android-0.1.2-debug.apk",
                    "size": 19000000
                  }
                ]
              },
              {
                "tag_name": "android-v0.2.0",
                "name": "Android v0.2.0 preview",
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.2.0",
                "draft": false,
                "prerelease": true,
                "assets": [
                  {
                    "name": "snow-english-android-0.2.0-debug.apk",
                    "browser_download_url": "https://example.com/snow-english-android-0.2.0-debug.apk"
                  }
                ]
              },
              {
                "tag_name": "android-v0.3.0",
                "name": "Draft release",
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.3.0",
                "draft": true,
                "prerelease": false,
                "assets": [
                  {
                    "name": "snow-english-android-0.3.0-debug.apk",
                    "browser_download_url": "https://example.com/snow-english-android-0.3.0-debug.apk"
                  }
                ]
              }
            ]
        """.trimIndent()
    }
}
