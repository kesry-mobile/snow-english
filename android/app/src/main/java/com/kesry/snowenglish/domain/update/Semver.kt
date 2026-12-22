package com.kesry.snowenglish.domain.update

/**
 * 语义化版本号（仅 major.minor.patch），用于比较当前版本与 GitHub Release 版本。
 * 与 VersionUtils 的区别：这里严格校验三段数字（可带 v 前缀），用于解析发布标签。
 */
data class Semver(val major: Int, val minor: Int, val patch: Int) : Comparable<Semver> {
    override fun compareTo(other: Semver): Int =
        compareValuesBy(this, other, { it.major }, { it.minor }, { it.patch })

    override fun toString(): String = "$major.$minor.$patch"

    companion object {
        private val PATTERN = Regex("^[vV]?(\\d+)\\.(\\d+)\\.(\\d+)$")

        /** 解析 "1.2.3" / "v1.2.3"；带后缀（如 1.2.3-beta）或格式不符时返回 null。 */
        fun parse(raw: String?): Semver? {
            val value = raw?.trim().orEmpty()
            val match = PATTERN.matchEntire(value) ?: return null
            val major = match.groupValues[1].toIntOrNull() ?: return null
            val minor = match.groupValues[2].toIntOrNull() ?: return null
            val patch = match.groupValues[3].toIntOrNull() ?: return null
            return Semver(major, minor, patch)
        }

        /**
         * candidate 是否比 current 新。
         * candidate 无法解析时返回 false；current 无法解析时，任何合法 candidate 都视为更新。
         */
        fun isNewer(candidate: String?, current: String?): Boolean {
            val candidateVersion = parse(candidate) ?: return false
            val currentVersion = parse(current) ?: return candidateVersion > Semver(0, 0, 0)
            return candidateVersion > currentVersion
        }
    }
}
