package com.kesry.snowenglish.domain.knowledge

/**
 * 知识资料页的纯文本逻辑（级别/领域、句数分布、词库包下载状态等），
 * 不依赖 Android/Compose，便于单元测试。
 */
object KnowledgeFormat {
    /** 词库等级中文名（含知识资料新增的 college / domain）。 */
    fun levelLabel(level: String): String = when (level.trim().lowercase()) {
        "primary" -> "小学"
        "junior" -> "初中"
        "senior" -> "高中"
        "college" -> "大学"
        "cet4" -> "CET-4"
        "domain" -> "专业领域"
        else -> level.ifBlank { "其他" }
    }

    /** 级别 + 领域标签，如「高中 · 科技」；领域为空时只显示级别。 */
    fun levelAndDomain(level: String, domain: String): String =
        listOf(levelLabel(level), domain.trim())
            .filter { it.isNotBlank() }
            .joinToString(" · ")

    /** 句子分类中文名：short 短句、long 长句、hard 长难句；其他值视为「全部」。 */
    fun sentenceKindLabel(kind: String): String = when (kind.trim().lowercase()) {
        "short" -> "短句"
        "long" -> "长句"
        "hard" -> "长难句"
        else -> "全部"
    }

    /** 资料卡片的统计文本：总句数、短/长/难句分布与单词数。 */
    fun statsText(
        sentenceCount: Int,
        shortCount: Int,
        longCount: Int,
        hardCount: Int,
        wordCount: Int,
    ): String = "共 ${sentenceCount.coerceAtLeast(0)} 句（短 ${shortCount.coerceAtLeast(0)} · " +
        "长 ${longCount.coerceAtLeast(0)} · 难 ${hardCount.coerceAtLeast(0)}）· " +
        "${wordCount.coerceAtLeast(0)} 词"

    /** 下载状态：未下载 / 已下载可更新 / 已下载可离线学习。 */
    fun packStatusText(isDownloaded: Boolean, hasUpdate: Boolean, downloadedCount: Int): String = when {
        !isDownloaded -> "词库包未下载"
        hasUpdate -> "词库包已下载 ${downloadedCount.coerceAtLeast(0)} 词，有新版本可更新"
        else -> "词库包已下载 ${downloadedCount.coerceAtLeast(0)} 词，可离线学习"
    }

    /** 已下载版本是否落后于最新版本（任一为空时不提示更新）。 */
    fun packNeedsUpdate(downloadedVersion: String, latestVersion: String): Boolean =
        downloadedVersion.isNotBlank() && latestVersion.isNotBlank() && downloadedVersion != latestVersion

    /** 资料对应的词库包代码：服务端为 knowledge-<id>，packCode 缺失时按约定回退。 */
    fun packCodeOf(id: Long, packCode: String): String =
        packCode.trim().ifBlank { "knowledge-$id" }

    /** 当前筛选下没有句子时的提示文案。 */
    fun emptySentenceMessage(kind: String): String = when (kind.trim().lowercase()) {
        "short" -> "该资料没有短句。"
        "long" -> "该资料没有长句。"
        "hard" -> "该资料没有长难句。"
        else -> "该资料暂无句子。"
    }
}
