package com.kesry.snowenglish

import com.kesry.snowenglish.domain.study.StudyNavigator
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * v0.4.0：学习会话导航（上一个/下一个、历史、已评价词回看、重学队列）纯逻辑测试。
 */
class StudyNavigationTest {
    private data class Card(val id: Long, val name: String)

    private val a = Card(1L, "a")
    private val b = Card(2L, "b")
    private val c = Card(3L, "c")

    private fun navigator() = StudyNavigator<Card> { it.id }

    @Test
    fun reset_startsAtFirstAndQueuesTheRest() {
        val nav = navigator()
        val first = nav.reset(listOf(a, b, c))
        assertSame(a, first)
        assertSame(a, nav.current)
        assertEquals(2, nav.queuedCount)
        assertEquals(0, nav.historySize)
        assertFalse(nav.canGoPrevious)
        assertFalse(nav.currentCompleted)
        assertFalse(nav.isCurrentHandled)
        assertEquals(0, nav.handledCount)
    }

    @Test
    fun reset_emptyListHasNoCurrent() {
        val nav = navigator()
        assertNull(nav.reset(emptyList()))
        assertNull(nav.current)
        assertFalse(nav.canGoPrevious)
        assertNull(nav.next())
    }

    @Test
    fun next_movesCurrentToHistoryAndPopsQueue() {
        val nav = navigator()
        nav.reset(listOf(a, b, c))
        assertSame(b, nav.next())
        assertSame(b, nav.current)
        assertEquals(1, nav.queuedCount)
        assertEquals(1, nav.historySize)
        assertTrue(nav.canGoPrevious)
        assertSame(c, nav.next())
        assertNull(nav.next())
        assertNull(nav.current)
    }

    @Test
    fun previous_returnsToPreviousAndRequeuesUnfinishedCurrentAtHead() {
        val nav = navigator()
        nav.reset(listOf(a, b, c))
        assertSame(b, nav.next())
        assertSame(a, nav.previous())
        assertSame(a, nav.current)
        assertFalse(nav.canGoPrevious)
        // b（未完成）放回队首，c 仍在队列中
        assertEquals(2, nav.queuedCount)
        assertSame(b, nav.next())
        assertSame(b, nav.current)
        assertSame(c, nav.next())
    }

    @Test
    fun previous_doesNotRequeueCompletedCurrent() {
        val nav = navigator()
        nav.reset(listOf(a, b, c))
        nav.markCompleted(a)
        nav.markHandled(a)
        nav.next() // b
        nav.markCompleted(b)
        nav.markHandled(b)
        nav.next() // c
        assertSame(b, nav.previous())
        assertTrue(nav.currentCompleted)
        assertEquals(1, nav.queuedCount) // c 放回队首
        assertSame(a, nav.previous())
        assertTrue(nav.currentCompleted)
        // b 已评价，不再放回队列：队列仍只有 c
        assertEquals(1, nav.queuedCount)
        assertNull(nav.previous())
        assertSame(a, nav.current)
        assertSame(c, nav.next())
    }

    @Test
    fun previous_withoutHistoryReturnsNullAndKeepsCurrent() {
        val nav = navigator()
        nav.reset(listOf(a, b))
        assertNull(nav.previous())
        assertSame(a, nav.current)
        assertEquals(1, nav.queuedCount)
    }

    @Test
    fun skippedCardCanBeReturnedToAndIsNotMarkedCompleted() {
        val nav = navigator()
        nav.reset(listOf(a, b))
        assertSame(b, nav.next()) // 跳过 a（未评价）
        assertFalse(nav.isCompleted(a))
        assertSame(a, nav.previous())
        assertSame(a, nav.current)
        assertFalse(nav.currentCompleted)
        assertFalse(nav.canGoPrevious)
        assertEquals(1, nav.queuedCount) // b 放回队首
    }

    @Test
    fun relearnWordReappearingCanBeRatedAgain() {
        val nav = navigator()
        nav.reset(listOf(a, b))
        // a 评价为“忘记”：标记已评价并排到队尾重学
        nav.markCompleted(a)
        nav.enqueueLast(a)
        assertSame(b, nav.next())
        assertEquals(1, nav.queuedCount)
        // b 评价完成
        nav.markCompleted(b)
        nav.markHandled(b)
        // 重学 a 再次出现：允许评分
        assertSame(a, nav.next())
        assertSame(a, nav.current)
        assertFalse(nav.currentCompleted)
        assertFalse(nav.isCompleted(a))
        // 重学后再次评价完成
        nav.markCompleted(a)
        nav.markHandled(a)
        assertNull(nav.next())
        assertEquals(2, nav.handledCount)
    }

    @Test
    fun handledCountDoesNotDoubleCountRepeatedSkipsOrRatings() {
        val nav = navigator()
        nav.reset(listOf(a, b))
        nav.markHandled(a)
        nav.markHandled(a)
        assertEquals(1, nav.handledCount)
        assertTrue(nav.isHandled(a))
        nav.markHandled(b)
        assertEquals(2, nav.handledCount)
        assertFalse(nav.isHandled(c))
    }

    @Test
    fun removeQueued_removesAllOccurrencesOfRememberedWord() {
        val nav = navigator()
        nav.reset(listOf(a, b, a))
        nav.markCompleted(a)
        nav.removeQueued(a)
        // 队列中 b 和 a（重学项）里的 a 都被移除，只剩 b
        assertSame(b, nav.next())
        assertNull(nav.next())
    }

    @Test
    fun historyTraversesMultipleCardsAndRestoresQueueOrder() {
        val nav = navigator()
        nav.reset(listOf(a, b, c))
        nav.next() // b, history [a]
        nav.next() // c, history [a, b]
        assertSame(b, nav.previous()) // current c 放回队首；history [a]
        assertSame(a, nav.previous()) // current b 放回队首 -> 队列 [b, c]；history []
        assertFalse(nav.canGoPrevious)
        assertSame(b, nav.next())
        assertSame(c, nav.next())
    }
}
