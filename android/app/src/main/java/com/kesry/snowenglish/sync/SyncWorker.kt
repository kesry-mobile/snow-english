package com.kesry.snowenglish.sync

import android.content.Context
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.kesry.snowenglish.SnowApp
import com.kesry.snowenglish.util.AppResult
import java.util.concurrent.TimeUnit

/**
 * 后台同步 Worker：网络可用时触发 SyncManager.sync()。
 * 可重试错误（网络/5xx/429）返回 retry，由 WorkManager 按指数退避重试（初始 30s）。
 */
class SyncWorker(
    appContext: Context,
    params: WorkerParameters,
) : CoroutineWorker(appContext, params) {
    override suspend fun doWork(): Result {
        val app = applicationContext as? SnowApp ?: return Result.success()
        return when (val result = app.container.syncManager.sync()) {
            is AppResult.Success -> Result.success()
            is AppResult.Failure -> if (result.retryable) Result.retry() else Result.success()
        }
    }
}

/** WorkManager 调度：每 6 小时周期同步 + 启动/登录/会话结束时的即时同步。 */
object SyncScheduler {
    private const val PERIODIC_WORK_NAME = "snow-sync-periodic"
    private const val ONE_TIME_WORK_NAME = "snow-sync-now"
    private const val PERIOD_HOURS = 6L
    private const val BACKOFF_SECONDS = 30L

    private fun networkConstraints(): Constraints = Constraints.Builder()
        .setRequiredNetworkType(NetworkType.CONNECTED)
        .build()

    fun schedulePeriodic(context: Context) {
        val request = PeriodicWorkRequestBuilder<SyncWorker>(PERIOD_HOURS, TimeUnit.HOURS)
            .setConstraints(networkConstraints())
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, BACKOFF_SECONDS, TimeUnit.SECONDS)
            .build()
        WorkManager.getInstance(context.applicationContext).enqueueUniquePeriodicWork(
            PERIODIC_WORK_NAME,
            ExistingPeriodicWorkPolicy.UPDATE,
            request,
        )
    }

    fun enqueueOneTime(context: Context) {
        val request = OneTimeWorkRequestBuilder<SyncWorker>()
            .setConstraints(networkConstraints())
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, BACKOFF_SECONDS, TimeUnit.SECONDS)
            .build()
        WorkManager.getInstance(context.applicationContext).enqueueUniqueWork(
            ONE_TIME_WORK_NAME,
            ExistingWorkPolicy.KEEP,
            request,
        )
    }
}
