package com.kesry.snowenglish.domain.study

/**
 * 会话导航（v0.4.0）：维护当前卡片、待学队列与浏览历史。纯逻辑，便于单元测试（StudyNavigationTest）。
 *
 * 语义：
 * - [reset]：队列首项作为当前卡片（不计入浏览历史）；
 * - [next]：当前卡片进入历史（不回队列），取队首作为下一张；队空返回 null（会话结束）；
 * - [previous]：从历史栈顶回到上一张；当前卡片若未完成（未评价/未记住）则放回队首；
 *   已完成的当前卡片不再放回，避免重复评分/重复计数；无历史时返回 null；
 * - [completed]：已评价或已记住的卡片，回看时由界面禁用评分/已记住；
 *   重学词重新入队成为当前卡片时由 [next] 自动移出 completed，允许再次评分；
 * - [handled]：已处理（评价/跳过/记住）的卡片，用于进度计数；重复处理不会重复计数。
 */
class StudyNavigator<T>(private val idOf: (T) -> Long) {
    private val queue = ArrayDeque<T>()
    private val history = ArrayDeque<T>()
    private val completedIds = mutableSetOf<Long>()
    private val handledIds = mutableSetOf<Long>()

    var current: T? = null
        private set

    val canGoPrevious: Boolean get() = history.isNotEmpty()

    val queuedCount: Int get() = queue.size

    val historySize: Int get() = history.size

    val currentCompleted: Boolean
        get() = current?.let { idOf(it) in completedIds } == true

    val isCurrentHandled: Boolean
        get() = current?.let { idOf(it) in handledIds } == true

    /** 已处理的唯一卡片数量（跳过/评价/记住均只计一次）。 */
    val handledCount: Int get() = handledIds.size

    /** 重置会话：首项为当前卡片，其余进入队列。 */
    fun reset(words: List<T>): T? {
        queue.clear()
        history.clear()
        completedIds.clear()
        handledIds.clear()
        queue.addAll(words)
        current = queue.removeFirstOrNull()
        current?.let { completedIds.remove(idOf(it)) }
        return current
    }

    /** 下一个：当前卡片进入历史，取队首；返回新当前卡片或 null（队列为空，结束会话）。 */
    fun next(): T? {
        current?.let { history.addLast(it) }
        val next = queue.removeFirstOrNull()
        current = next
        if (next != null) {
            // 重学词再次出现：允许重新评分
            completedIds.remove(idOf(next))
        }
        return next
    }

    /**
     * 上一个：回到历史上一张，并把当前未完成卡放回队首。
     * 当前已完成（已评价/已记住）卡不放回；没有历史时返回 null。
     */
    fun previous(): T? {
        val previous = history.removeLastOrNull() ?: return null
        current?.let { cur ->
            if (idOf(cur) !in completedIds) {
                queue.addFirst(cur)
            }
        }
        current = previous
        return previous
    }

    /** 标记当前/指定卡片已评价或已记住（回看时禁用评分）。 */
    fun markCompleted(value: T) {
        completedIds.add(idOf(value))
    }

    /** 标记已处理（计入进度，多次标记只计一次）。 */
    fun markHandled(value: T) {
        handledIds.add(idOf(value))
    }

    fun isCompleted(value: T): Boolean = idOf(value) in completedIds

    fun isHandled(value: T): Boolean = idOf(value) in handledIds

    /** “忘记”后把卡片重新排到队尾重学。 */
    fun enqueueLast(value: T) {
        queue.addLast(value)
    }

    /** 已记住时移除该词在本轮队列中的所有待学项（含重学排队项）与重复的历史项。 */
    fun removeQueued(value: T) {
        val id = idOf(value)
        queue.removeAll { idOf(it) == id }
        history.removeAll { idOf(it) == id }
    }
}
