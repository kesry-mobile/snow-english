package com.kesry.snowenglish.data.local

import android.content.Context
import androidx.room.Database
import androidx.room.Room
import androidx.room.RoomDatabase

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
    ],
    version = 1,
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

    companion object {
        private const val DB_NAME = "snow-english.db"

        fun build(context: Context): AppDatabase =
            Room.databaseBuilder(context.applicationContext, AppDatabase::class.java, DB_NAME)
                .fallbackToDestructiveMigration()
                .build()
    }
}
