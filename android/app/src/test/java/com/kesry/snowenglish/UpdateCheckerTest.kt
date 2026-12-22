package com.kesry.snowenglish

import com.kesry.snowenglish.data.update.RELEASES_API_URL
import com.kesry.snowenglish.data.update.UpdateCheckResult
import com.kesry.snowenglish.data.update.UpdateChecker
import com.kesry.snowenglish.data.update.UpdateError
import com.kesry.snowenglish.data.update.UpdateHttpClient
import com.kesry.snowenglish.data.update.UpdateHttpResponse
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

/** 检查更新：请求头/URL、结果映射与错误分支（网络错误、限流、无 release、无 APK、解析失败）。 */
class UpdateCheckerTest {
    private class FakeHttpClient(
        private val responder: (String, Map<String, String>) -> UpdateHttpResponse,
    ) : UpdateHttpClient {
        var calls: Int = 0
        var lastUrl: String? = null
        var lastHeaders: Map<String, String> = emptyMap()

        override suspend fun get(url: String, headers: Map<String, String>): UpdateHttpResponse {
            calls++
            lastUrl = url
            lastHeaders = headers
            return responder(url, headers)
        }
    }

    private fun checker(
        body: String = RELEASES_JSON,
        code: Int = 200,
        current: String = "0.1.1",
    ): Pair<UpdateChecker, FakeHttpClient> {
        val fake = FakeHttpClient { _, _ -> UpdateHttpResponse(code, body) }
        return UpdateChecker(fake, currentVersionProvider = { current }) to fake
    }

    private fun failureOf(result: UpdateCheckResult): UpdateCheckResult.Failure {
        assertTrue("expected Failure but was $result", result is UpdateCheckResult.Failure)
        return result as UpdateCheckResult.Failure
    }

    // ── 正常流程 ──────────────────────────────────────────────────────

    @Test
    fun check_updateAvailable_returnsLatestApkUrlAndReleaseNotes() = runBlocking {
        val (checker, _) = checker(current = "0.1.1")
        val result = checker.check()
        assertTrue(result is UpdateCheckResult.UpdateAvailable)
        val update = result as UpdateCheckResult.UpdateAvailable
        assertEquals("0.1.1", update.currentVersion)
        assertEquals("0.1.2", update.latestVersion)
        assertEquals(
            "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.2/snow-english-android-0.1.2-debug.apk",
            update.downloadUrl,
        )
        assertEquals("https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.1.2", update.releaseUrl)
        assertTrue(update.notes.contains("支持检查更新"))
        assertEquals("2026-12-22T06:00:00Z", update.publishedAt)
        assertTrue(update.hasApk)
    }

    @Test
    fun check_upToDate_whenCurrentEqualsLatest() = runBlocking {
        val (checker, _) = checker(current = "0.1.2")
        val result = checker.check()
        assertTrue(result is UpdateCheckResult.UpToDate)
        val upToDate = result as UpdateCheckResult.UpToDate
        assertEquals("0.1.2", upToDate.currentVersion)
        assertEquals("0.1.2", upToDate.latestVersion)
        assertEquals("https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.1.2", upToDate.releaseUrl)
    }

    @Test
    fun check_upToDate_whenCurrentIsNewerThanLatest() = runBlocking {
        val (checker, _) = checker(current = "0.2.0")
        val result = checker.check()
        assertTrue(result is UpdateCheckResult.UpToDate)
        assertEquals("0.1.2", (result as UpdateCheckResult.UpToDate).latestVersion)
    }

    @Test
    fun check_ignoresDraftPrereleaseAndNonAndroidReleases() = runBlocking {
        // RELEASES_JSON 中还有 android-v0.2.0（prerelease）、android-v0.3.0（draft）、server-v0.3.0
        val (checker, _) = checker(current = "0.1.1")
        val update = checker.check() as UpdateCheckResult.UpdateAvailable
        assertEquals("0.1.2", update.latestVersion)
    }

    @Test
    fun check_newerReleaseWithoutApk_returnsAvailableWithoutDownloadUrl() = runBlocking {
        val json = """
            [
              {
                "tag_name": "android-v0.2.0", "name": "Android v0.2.0", "draft": false, "prerelease": false,
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.2.0",
                "body": "No apk attached", "assets": [ { "name": "source.zip", "browser_download_url": "https://example.com/source.zip" } ]
              }
            ]
        """.trimIndent()
        val (checker, _) = checker(body = json, current = "0.1.2")
        val result = checker.check()
        assertTrue(result is UpdateCheckResult.UpdateAvailable)
        val update = result as UpdateCheckResult.UpdateAvailable
        assertEquals("0.2.0", update.latestVersion)
        assertNull(update.downloadUrl)
        assertFalse(update.hasApk)
        assertEquals("https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.2.0", update.releaseUrl)
        assertEquals("No apk attached", update.notes)
    }

    @Test
    fun check_fallsBackToReleasesPage_whenHtmlUrlMissing() = runBlocking {
        val json = """
            [
              {
                "tag_name": "android-v0.2.0", "draft": false, "prerelease": false,
                "assets": [ { "name": "app.apk", "browser_download_url": "https://example.com/app.apk" } ]
              }
            ]
        """.trimIndent()
        val (checker, _) = checker(body = json, current = "0.1.1")
        val update = checker.check() as UpdateCheckResult.UpdateAvailable
        assertEquals("https://github.com/kesry-mobile/snow-english/releases", update.releaseUrl)
        assertEquals("https://example.com/app.apk", update.downloadUrl)
    }

    @Test
    fun check_toleratesNullFieldsAndMissingAssets() = runBlocking {
        val json = """
            [
              {
                "tag_name": "android-v0.1.2", "name": null, "html_url": "", "body": null, "published_at": null,
                "draft": false, "prerelease": false, "assets": null
              }
            ]
        """.trimIndent()
        val (checker, _) = checker(body = json, current = "0.1.1")
        val result = checker.check()
        assertTrue(result is UpdateCheckResult.UpdateAvailable)
        val update = result as UpdateCheckResult.UpdateAvailable
        assertEquals("0.1.2", update.latestVersion)
        assertNull(update.downloadUrl)
        assertEquals("", update.notes)
        assertEquals("", update.publishedAt)
        assertEquals("https://github.com/kesry-mobile/snow-english/releases", update.releaseUrl)
    }

    @Test
    fun check_unparseableCurrentVersion_treatsAnyReleaseAsNewer() = runBlocking {
        val (checker, _) = checker(current = "dev-build")
        val result = checker.check()
        assertTrue(result is UpdateCheckResult.UpdateAvailable)
        assertEquals("0.1.2", (result as UpdateCheckResult.UpdateAvailable).latestVersion)
    }

    // ── 请求参数 ──────────────────────────────────────────────────────

    @Test
    fun check_sendsGitHubApiHeadersAndExpectedUrl() = runBlocking {
        val (checker, fake) = checker(current = "0.1.1")
        checker.check()
        assertEquals(1, fake.calls)
        assertEquals(RELEASES_API_URL, fake.lastUrl)
        assertTrue(fake.lastUrl!!.startsWith("https://api.github.com/repos/kesry-mobile/snow-english/releases"))
        assertTrue(fake.lastUrl!!.contains("per_page=30"))
        assertEquals("application/vnd.github+json", fake.lastHeaders["Accept"])
        assertEquals("snow-english-android", fake.lastHeaders["User-Agent"])
    }

    // ── 错误分支 ──────────────────────────────────────────────────────

    @Test
    fun check_rateLimited403_returnsReadableRateLimitFailure() = runBlocking {
        val (checker, _) = checker(code = 403, body = """{"message":"API rate limit exceeded"}""")
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.RATE_LIMITED, failure.error)
        assertTrue(failure.message.contains("403"))
        assertTrue(failure.message.contains("频繁"))
    }

    @Test
    fun check_rateLimited429_returnsRateLimitFailure() = runBlocking {
        val (checker, _) = checker(code = 429, body = "")
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.RATE_LIMITED, failure.error)
        assertTrue(failure.message.contains("429"))
    }

    @Test
    fun check_notFound404_returnsHttpFailure() = runBlocking {
        val (checker, _) = checker(code = 404, body = """{"message":"Not Found"}""")
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.HTTP, failure.error)
        assertTrue(failure.message.contains("404"))
    }

    @Test
    fun check_serverError_returnsHttpFailure() = runBlocking {
        val (checker, _) = checker(code = 500, body = "oops")
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.HTTP, failure.error)
        assertTrue(failure.message.contains("500"))
    }

    @Test
    fun check_networkError_returnsNetworkFailure() = runBlocking {
        val fake = FakeHttpClient { _, _ -> throw IOException("connection refused") }
        val checker = UpdateChecker(fake, currentVersionProvider = { "0.1.1" })
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.NETWORK, failure.error)
        assertTrue(failure.message.contains("网络"))
    }

    @Test
    fun check_unexpectedException_returnsNetworkFailureWithMessage() = runBlocking {
        val fake = FakeHttpClient { _, _ -> throw IllegalStateException("boom") }
        val checker = UpdateChecker(fake, currentVersionProvider = { "0.1.1" })
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.NETWORK, failure.error)
        assertTrue(failure.message.contains("boom"))
    }

    @Test
    fun check_invalidJson_returnsParseFailure() = runBlocking {
        val (checker, _) = checker(body = "not-json", current = "0.1.1")
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.PARSE, failure.error)
    }

    @Test
    fun check_unexpectedJsonShape_returnsParseFailure() = runBlocking {
        val (checker, _) = checker(body = """{"message":"Not Found"}""", current = "0.1.1")
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.PARSE, failure.error)
    }

    @Test
    fun check_emptyReleases_returnsNoReleasesFailure() = runBlocking {
        val (checker, _) = checker(body = "[]", current = "0.1.1")
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.NO_RELEASES, failure.error)
        assertTrue(failure.message.contains("暂无"))
    }

    @Test
    fun check_onlyNonStableReleases_returnsNoReleasesFailure() = runBlocking {
        val json = """
            [
              { "tag_name": "server-v0.9.0", "draft": false, "prerelease": false, "assets": [] },
              { "tag_name": "android-v0.9.0", "draft": false, "prerelease": true, "assets": [] },
              { "tag_name": "android-v0.9.1", "draft": true, "prerelease": false, "assets": [] },
              { "tag_name": "android-vnext", "draft": false, "prerelease": false, "assets": [] }
            ]
        """.trimIndent()
        val (checker, _) = checker(body = json, current = "0.1.1")
        val failure = failureOf(checker.check())
        assertEquals(UpdateError.NO_RELEASES, failure.error)
    }

    private companion object {
        val RELEASES_JSON = """
            [
              {
                "tag_name": "server-v0.3.0", "name": "Server v0.3.0", "draft": false, "prerelease": false, "assets": []
              },
              {
                "tag_name": "android-v0.1.1", "name": "Android v0.1.1", "draft": false, "prerelease": false,
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.1.1",
                "assets": [
                  { "name": "snow-english-android-0.1.1-debug.apk", "browser_download_url": "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.1/snow-english-android-0.1.1-debug.apk" }
                ]
              },
              {
                "tag_name": "android-v0.1.2", "name": "Android v0.1.2", "draft": false, "prerelease": false,
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.1.2",
                "body": "## 更新内容\n- 支持检查更新", "published_at": "2026-12-22T06:00:00Z",
                "assets": [
                  { "name": "notes.txt", "browser_download_url": "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.2/notes.txt" },
                  { "name": "snow-english-android-0.1.2-debug.apk", "browser_download_url": "https://github.com/kesry-mobile/snow-english/releases/download/android-v0.1.2/snow-english-android-0.1.2-debug.apk" }
                ]
              },
              {
                "tag_name": "android-v0.2.0", "name": "Android v0.2.0 preview", "draft": false, "prerelease": true,
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.2.0",
                "assets": [ { "name": "snow-english-android-0.2.0-debug.apk", "browser_download_url": "https://example.com/0.2.0.apk" } ]
              },
              {
                "tag_name": "android-v0.3.0", "name": "Draft release", "draft": true, "prerelease": false,
                "html_url": "https://github.com/kesry-mobile/snow-english/releases/tag/android-v0.3.0",
                "assets": [ { "name": "snow-english-android-0.3.0-debug.apk", "browser_download_url": "https://example.com/0.3.0.apk" } ]
              }
            ]
        """.trimIndent()
    }
}
