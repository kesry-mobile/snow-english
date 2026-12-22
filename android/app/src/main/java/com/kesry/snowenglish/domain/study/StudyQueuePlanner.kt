package com.kesry.snowenglish.domain.study

/**
 * 学习队列排序（v0.3.0）：到期复习词 → 优先词（重复次数高）→ 新词。
 * 按 id 去重并保持各组内原有顺序（纯函数，便于单元测试 StudyQueuePlannerTest）。
 */
object StudyQueuePlanner {
    /** 单次会话最多加入的优先词数量（对应 GET /priority?limit=20）。 */
    const val MAX_PRIORITY_WORDS: Int = 20

    fun <T> merge(
        due: List<T>,
        priority: List<T>,
        new: List<T>,
        idOf: (T) -> Long,
        priorityLimit: Int = MAX_PRIORITY_WORDS,
    ): List<T> {
        val seen = HashSet<Long>()
        val result = ArrayList<T>(due.size + priority.size + new.size)
        fun append(items: List<T>) {
            for (item in items) {
                if (seen.add(idOf(item))) result.add(item)
            }
        }
        append(due)
        append(priority.take(priorityLimit.coerceAtLeast(0)))
        append(new)
        return result
    }
}
