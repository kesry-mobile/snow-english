package com.kesry.snowenglish.data.local

/**
 * 增量数据库迁移语句（只加列/建表，不删除或重建已有表，保留用户学习数据）。
 * 单独抽成常量便于单元测试检查（DatabaseMigrationsTest）。
 */
object DatabaseMigrations {
    /** v2 → v3：progress 增加“已记住”静默截止时间（0 表示未 snooze）。 */
    const val ADD_PROGRESS_SNOOZED_UNTIL =
        "ALTER TABLE progress ADD COLUMN snoozedUntil INTEGER NOT NULL DEFAULT 0"

    /** v2 → v3：wordbook 增加“已记住”静默截止时间（0 表示未 snooze）。 */
    const val ADD_WORDBOOK_SNOOZED_UNTIL =
        "ALTER TABLE wordbook ADD COLUMN snoozedUntil INTEGER NOT NULL DEFAULT 0"

    /** v2 → v3：sentence_examples 增加句子重复出现次数。 */
    const val ADD_EXAMPLE_OCCURRENCES =
        "ALTER TABLE sentence_examples ADD COLUMN occurrences INTEGER NOT NULL DEFAULT 0"
}
