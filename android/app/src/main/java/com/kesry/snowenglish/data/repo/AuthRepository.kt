package com.kesry.snowenglish.data.repo

import androidx.room.withTransaction
import com.kesry.snowenglish.data.local.AppDatabase
import com.kesry.snowenglish.data.prefs.UserPrefs
import com.kesry.snowenglish.data.remote.ApiService
import com.kesry.snowenglish.data.remote.ChangePasswordRequest
import com.kesry.snowenglish.data.remote.LoginRequest
import com.kesry.snowenglish.data.remote.RegisterRequest
import com.kesry.snowenglish.data.remote.UpdateMeRequest
import com.kesry.snowenglish.data.remote.UserDto
import com.kesry.snowenglish.data.remote.apiCall
import com.kesry.snowenglish.util.AppResult

/** 账号与用户信息：登录、注册、修改密码、/me、修改每日目标、退出登录。 */
class AuthRepository(
    private val api: ApiService,
    private val prefs: UserPrefs,
    private val db: AppDatabase,
    private val meta: MetaStore,
) {
    suspend fun login(username: String, password: String): AppResult<UserDto> {
        val result = apiCall { api.login(LoginRequest(username = username.trim(), password = password)) }
        return when (result) {
            is AppResult.Success -> {
                val body = result.data
                if (body.token.isBlank()) {
                    AppResult.Failure("服务器返回的登录凭证为空")
                } else {
                    // v0.9.1：先确认本地数据归属（换了账号或服务器则清空），再写入登录态
                    bindOwner(body.user.username.ifBlank { username.trim() })
                    prefs.setAuth(body.token, body.user)
                    AppResult.Success(body.user)
                }
            }
            is AppResult.Failure -> result
        }
    }

    suspend fun register(username: String, password: String, displayName: String): AppResult<UserDto> {
        val result = apiCall {
            api.register(
                RegisterRequest(
                    username = username.trim(),
                    password = password,
                    displayName = displayName.trim().ifBlank { null },
                ),
            )
        }
        return when (result) {
            is AppResult.Success -> {
                val body = result.data
                if (body.token.isBlank()) {
                    if (body.pending) {
                        // 服务端注册模式为 approval：账号已创建，等待管理员审核（登录接口不会返回 pending）。
                        AppResult.Failure("注册成功，请等待管理员审核后再登录")
                    } else {
                        AppResult.Failure("服务器返回的登录凭证为空")
                    }
                } else {
                    bindOwner(body.user.username.ifBlank { username.trim() })
                    prefs.setAuth(body.token, body.user)
                    AppResult.Success(body.user)
                }
            }
            is AppResult.Failure -> result
        }
    }

    /**
     * 修改密码（v0.9.1）：POST /auth/change-password，成功后保存服务端返回的新 token（旧 token 已失效）。
     * 当前密码不正确时服务端返回 400 INVALID_CURRENT_PASSWORD（“当前密码不正确”），这里原样返回服务端提示。
     */
    suspend fun changePassword(currentPassword: String, newPassword: String): AppResult<Unit> {
        val result = apiCall {
            api.changePassword(ChangePasswordRequest(currentPassword = currentPassword, newPassword = newPassword))
        }
        return when (result) {
            is AppResult.Success -> {
                val body = result.data
                if (body.token.isBlank()) {
                    AppResult.Failure("密码已修改，但服务器未返回新的登录凭证，请重新登录")
                } else {
                    prefs.setAuth(body.token, body.user)
                    AppResult.Success(Unit)
                }
            }
            is AppResult.Failure -> result
        }
    }

    /** 获取当前用户信息并刷新本地显示名/每日目标。 */
    suspend fun refreshMe(): AppResult<UserDto> {
        pushPendingDailyGoal()
        val result = apiCall { api.me() }
        if (result is AppResult.Success) {
            // 本地有尚未同步的每日目标时，不用服务端旧值覆盖
            val hasPendingGoal = meta.get(MetaKeys.PENDING_DAILY_GOAL) != null
            prefs.setProfile(result.data.displayName, if (hasPendingGoal) null else result.data.dailyGoal)
        }
        return result
    }

    /**
     * 修改每日目标：先保存本地，再 PATCH /me。
     * 离线/5xx 时记录到 meta，后续同步（refreshMe / SyncManager）会补传；4xx 返回失败。
     */
    suspend fun updateDailyGoal(goal: Int): AppResult<Unit> {
        val clamped = goal.coerceIn(5, 500)
        prefs.setDailyGoal(clamped)
        val result = apiCall { api.updateMe(UpdateMeRequest(dailyGoal = clamped)) }
        return when (result) {
            is AppResult.Success -> {
                prefs.setProfile(result.data.displayName, result.data.dailyGoal)
                meta.remove(MetaKeys.PENDING_DAILY_GOAL)
                AppResult.Success(Unit)
            }
            is AppResult.Failure -> {
                if (result.retryable) {
                    meta.putInt(MetaKeys.PENDING_DAILY_GOAL, clamped)
                    AppResult.Success(Unit)
                } else {
                    result
                }
            }
        }
    }

    private suspend fun pushPendingDailyGoal() {
        val pending = meta.get(MetaKeys.PENDING_DAILY_GOAL)?.toIntOrNull() ?: return
        val result = apiCall { api.updateMe(UpdateMeRequest(dailyGoal = pending)) }
        if (result is AppResult.Success) {
            meta.remove(MetaKeys.PENDING_DAILY_GOAL)
        }
    }

    /** 退出登录：清除 token 与本地缓存数据（保留服务器地址、每日目标、TTS 语速等设置）。 */
    suspend fun logout() {
        prefs.clearAuth()
        clearLocalUserData()
    }

    /**
     * v0.9.1：登录 / 注册成功后、写入登录态之前调用。
     * 本地数据已有归属且与新账号（或新服务器）不同 → 先清空上一个账号的本地数据，
     * 避免其未同步的记录被上传 / 展示在新账号下；尚无归属（首次登录、退出登录之后）或同一账号 → 保留。
     * 随后记录新的归属。这里不清除登录态。
     */
    private suspend fun bindOwner(username: String) {
        val owner = AccountOwner.key(prefs.current().serverUrl, username)
        if (AccountOwner.shouldClearLocalData(meta.get(MetaKeys.OWNER_ACCOUNT), owner)) {
            clearLocalUserData()
        }
        meta.put(MetaKeys.OWNER_ACCOUNT, owner)
    }

    /**
     * 清空与账号相关的本地数据（词库、语法、进度、单词本、统计、待同步队列、meta），回到首次登录前的状态；
     * 保留服务器地址、每日目标、TTS 等设置。退出登录与“切换到其他账号登录”共用。
     */
    private suspend fun clearLocalUserData() {
        // 一个事务内清空：与正在进行的同步交错时，不会出现“进度已清、归属还在”的中间状态。
        db.withTransaction {
            db.packDao().clear()
            db.wordDao().clear()
            db.grammarDao().clear()
            db.progressDao().clear()
            db.wordbookDao().clear()
            db.dailyStatsDao().clear()
            db.pendingDao().clear()
            db.metaDao().clear()
            db.sentenceExampleDao().clear()
        }
        prefs.setCurrentPack("")
    }
}
