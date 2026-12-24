package com.kesry.snowenglish.data.remote

import com.kesry.snowenglish.util.ServerUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.Interceptor
import okhttp3.Response
import java.io.IOException
import java.util.TimeZone

/**
 * 把 Retrofit 的相对路径请求改写为 <当前服务器地址>/api/v1/<path>，
 * 这样用户在设置页切换服务器地址后无需重建 Retrofit。
 */
class BaseUrlInterceptor(private val serverUrlProvider: () -> String) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        val server = serverUrlProvider().trim()
        val target = ServerUrl.apiBase(server)
        val query = request.url.encodedQuery?.let { "?$it" }.orEmpty()
        val fullUrl = target + request.url.encodedPath + query
        val newUrl = fullUrl.toHttpUrlOrNull() ?: throw IOException("服务器地址无效：$server")
        val newRequest = request.newBuilder().url(newUrl).build()
        return chain.proceed(newRequest)
    }
}

/**
 * 附加 Authorization: Bearer <token>；带 token 的请求返回 401 时通知上层清除登录态。
 */
class AuthInterceptor(
    private val tokenProvider: () -> String?,
    private val onUnauthorized: () -> Unit,
) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val token = tokenProvider()
        val original = chain.request()
        val request = if (!token.isNullOrBlank()) {
            original.newBuilder().header("Authorization", "Bearer $token").build()
        } else {
            original
        }
        val response = chain.proceed(request)
        // 只在 401 对应的仍是当前保存的 token 时才通知登出：修改密码后，旧 token 的迟到响应不应清掉新登录态。
        if (response.code == 401 && !token.isNullOrBlank() && tokenProvider() == token) {
            onUnauthorized()
        }
        return response
    }
}

/** 本地时区偏移的纯计算（v0.9.1，便于单元测试）。 */
object TimezoneOffset {
    /** 请求头名；值为 UTC 以东的分钟数（东八区 = 480，UTC−5 = -300）。 */
    const val HEADER_NAME = "X-Timezone-Offset"

    /** 时区 [zone] 在时刻 [epochMs] 相对 UTC 的偏移（分钟）；同一时区在夏令时切换前后结果不同。 */
    fun minutesEastOfUtc(zone: TimeZone, epochMs: Long): Int = zone.getOffset(epochMs) / 60_000

    /** 手机当前默认时区此刻的偏移。 */
    fun current(): Int = minutesEastOfUtc(TimeZone.getDefault(), System.currentTimeMillis())
}

/**
 * v0.9.1：为每个 API 请求附加 `X-Timezone-Offset`（本地时区相对 UTC 的分钟数），
 * 服务端据此按用户所在的日历日计算“今天”与连续打卡。偏移在每次请求时重新计算，以正确处理夏令时。
 */
class TimezoneOffsetInterceptor(
    private val offsetProvider: () -> Int = { TimezoneOffset.current() },
) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request().newBuilder()
            .header(TimezoneOffset.HEADER_NAME, offsetProvider().toString())
            .build()
        return chain.proceed(request)
    }
}
