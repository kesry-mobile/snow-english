package com.kesry.snowenglish.util

/** 统一的请求结果封装：Success 携带数据，Failure 携带可直接展示的中文信息。 */
sealed interface AppResult<out T> {
    data class Success<T>(val data: T) : AppResult<T>

    data class Failure(
        val message: String,
        val code: String? = null,
        val httpStatus: Int? = null,
        /** 网络错误 / 5xx / 429 可重试；其余 4xx 重试无意义。 */
        val retryable: Boolean = false,
    ) : AppResult<Nothing>
}

fun <T> AppResult<T>.dataOrNull(): T? = (this as? AppResult.Success)?.data

fun AppResult<*>.errorMessage(): String? = (this as? AppResult.Failure)?.message
