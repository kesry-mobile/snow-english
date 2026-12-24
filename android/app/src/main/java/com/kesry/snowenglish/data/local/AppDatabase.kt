package com.kesry.snowenglish.data.local

import android.content.Context
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase

@Database(
    entities = [
        PackEntity::class,
        WordEntity::class,
        GrammarEntity::class,
        ProgressEntity::class,
        WordbookEntity::class,
        DailyStatsEntity::class,
        PendingEntity::class,
        MetaEntity::class,
        SentenceExampleEntity::class,
    ],
    version = 3,
    exportSchema = false,
)
abstract class AppDatabase : RoomDatabase() {
    abstract fun packDao(): PackDao

    abstract fun wordDao(): WordDao

    abstract fun grammarDao(): GrammarDao

    abstract fun progressDao(): ProgressDao

    abstract fun wordbookDao(): WordbookDao

    abstract fun dailyStatsDao(): DailyStatsDao

    abstract fun pendingDao(): PendingDao

    abstract fun metaDao(): MetaDao

    abstract fun sentenceExampleDao(): SentenceExampleDao

    companion object {
        private const val DB_NAME = "snow-english.db"

        /**
         * v1 → v2：新增“更多例句”缓存表。只建新表，保留既有学习进度、词库、单词本等数据。
         * 建表语句与 [SentenceExampleEntity] 的 Room 生成结构保持一致。
         */
        val MIGRATION_1_2: Migration = object : Migration(1, 2) {
            override fun migrate(db: SupportSQLiteDatabase) {
                db.execSQL(
                    "CREATE TABLE IF NOT EXISTS `sentence_examples` (" +
                        "`word` TEXT NOT NULL, " +
                        "`sentenceId` INTEGER NOT NULL, " +
                        "`passageId` INTEGER NOT NULL, " +
                        "`text` TEXT NOT NULL, " +
                        "`translation` TEXT NOT NULL, " +
                        "`grammarJson` TEXT NOT NULL, " +
                        "`sourceUrl` TEXT NOT NULL, " +
                        "`createdAt` INTEGER NOT NULL, " +
                        "`updatedAt` INTEGER NOT NULL, " +
                        "PRIMARY KEY(`word`, `sentenceId`))",
                )
            }
        }

        /**
         * v2 → v3（v0.3.0）：progress / wordbook 增加 snoozedUntil（“已记住”30 天静默），
         * sentence_examples 增加 occurrences。仅 ALTER TABLE 加列，不清空任何已有数据。
         */
        val MIGRATION_2_3: Migration = object : Migration(2, 3) {
            override fun migrate(db: SupportSQLiteDatabase) {
                db.execSQL(DatabaseMigrations.ADD_PROGRESS_SNOOZED_UNTIL)
                db.execSQL(DatabaseMigrations.ADD_WORDBOOK_SNOOZED_UNTIL)
                db.execSQL(DatabaseMigrations.ADD_EXAMPLE_OCCURRENCES)
            }
        }

        fun build(context: Context): AppDatabase =
            Room.databaseBuilder(context.applicationContext, AppDatabase::class.java, DB_NAME)
                .addMigrations(MIGRATION_1_2, MIGRATION_2_3)
                // v0.9.1：仅在降级安装时清库；升级缺少迁移时不再静默清空学习数据（直接报错暴露遗漏的迁移）
                .fallbackToDestructiveMigrationOnDowngrade()
                .build()
    }
}
