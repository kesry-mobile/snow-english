package com.kesry.snowenglish.util

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.json.Json

/** 全应用共用的 JSON 配置（网络与本地缓存字段序列化）。 */
@OptIn(ExperimentalSerializationApi::class)
object AppJson {
    val instance: Json = Json {
        ignoreUnknownKeys = true
        explicitNulls = false
        encodeDefaults = true
        isLenient = true
        coerceInputValues = true
    }
}
