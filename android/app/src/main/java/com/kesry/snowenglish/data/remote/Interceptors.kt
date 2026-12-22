package com.kesry.snowenglish.data.remote

import com.kesry.snowenglish.util.ServerUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.Interceptor
import okhttp3.Response
import java.io.IOException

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
        if (response.code == 401 && !token.isNullOrBlank()) {
            onUnauthorized()
        }
        return response
    }
}
