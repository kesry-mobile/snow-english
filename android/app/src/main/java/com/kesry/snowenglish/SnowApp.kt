package com.kesry.snowenglish

import android.app.Application
import com.kesry.snowenglish.di.AppContainer
import com.kesry.snowenglish.sync.SyncScheduler

class SnowApp : Application() {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        container = AppContainer(this)
        // 周期同步（每 6 小时，需网络）+ 启动时触发一次同步（未登录时 Worker 会跳过）
        SyncScheduler.schedulePeriodic(this)
        SyncScheduler.enqueueOneTime(this)
    }
}
