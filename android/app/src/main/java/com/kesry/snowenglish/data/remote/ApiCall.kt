package com.kesry.snowenglish.data.remote

import com.kesry.snowenglish.util.AppJson
import com.kesry.snowenglish.util.AppResult
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.decodeFromString
import retrofit2.HttpException
import java.io.IOException

/**
 * 统一包装 Retrofit 调用：把 HttpException / IOException 转换为带中文提示的 AppResult.Failure，
 * 并解析服务端统一错误体 {"error":{"code","message"}}。
 */
suspend fun <T> apiCall(block: suspend () -> T): AppResult<T> = try {
    AppResult.Success(block())
} catch (e: CancellationException) {
    throw e
} catch (e: HttpException) {
    val status = e.code()
    val raw = try {
        e.response()?.errorBody()?.string()
    } catch (ex: Exception) {
        null
    }
    val parsed = raw?.let { body ->
        runCatching { AppJson.instance.decodeFromString<ApiErrorEnvelope>(body) }.getOrNull()
    }
    val message = parsed?.error?.message?.takeIf { it.isNotBlank() }
        ?: when (status) {
            401 -> "登录已失效，请重新登录"
            403 -> "没有权限执行该操作"
            404 -> "请求的资源不存在"
            429 -> "请求过于频繁，请稍后再试"
            else -> "请求失败（HTTP $status）"
        }
    AppResult.Failure(
        message = message,
        code = parsed?.error?.code,
        httpStatus = status,
        retryable = status >= 500 || status == 429,
    )
} catch (e: IOException) {
    AppResult.Failure(message = "网络连接失败，请检查网络或服务器地址", code = "NETWORK", retryable = true)
} catch (e: Exception) {
    AppResult.Failure(message = e.message ?: "未知错误")
}
