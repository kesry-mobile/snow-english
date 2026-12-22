package com.kesry.snowenglish.util

/** 服务器地址规范化：用户可填写根地址或带 /api/v1 的地址，统一存根地址。 */
object ServerUrl {
    private val PATTERN = Regex("^https?://[A-Za-z0-9.\\-]+(:\\d{1,5})?(/[A-Za-z0-9._~\\-/]*)?$")

    fun normalize(raw: String): String {
        var value = raw.trim()
        if (value.isEmpty()) return ""
        if (!value.startsWith("http://", ignoreCase = true) && !value.startsWith("https://", ignoreCase = true)) {
            value = "http://$value"
        }
        value = value.trimEnd('/')
        if (value.endsWith("/api/v1")) {
            value = value.removeSuffix("/api/v1").trimEnd('/')
        }
        return value
    }

    fun isValid(raw: String): Boolean {
        val value = normalize(raw)
        if (value.isEmpty()) return false
        return PATTERN.matches(value)
    }

    /** 得到 Retrofit 使用的 API 根地址（<server>/api/v1）。 */
    fun apiBase(serverUrl: String): String {
        val base = normalize(serverUrl).ifEmpty { "https://api.snow-english.example" }
        return if (base.endsWith("/api/v1")) base else "$base/api/v1"
    }
}
