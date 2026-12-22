package com.kesry.snowenglish.util

/** 版本号解析：versionCode = major * 10000 + minor * 100 + patch（与 Gradle 构建脚本保持一致）。 */
object VersionUtils {
    fun parse(name: String): Triple<Int, Int, Int> {
        val parts = name.trim().removePrefix("v").removePrefix("V").split(".")
        val major = parts.getOrNull(0)?.toIntOrNull()?.coerceAtLeast(0) ?: 0
        val minor = parts.getOrNull(1)?.toIntOrNull()?.coerceAtLeast(0) ?: 0
        val patch = parts.getOrNull(2)?.toIntOrNull()?.coerceAtLeast(0) ?: 0
        return Triple(major, minor, patch)
    }

    fun versionCodeOf(name: String): Int {
        val (major, minor, patch) = parse(name)
        return major * 10000 + minor * 100 + patch
    }
}
