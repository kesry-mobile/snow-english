package com.kesry.snowenglish.data.repo

import com.kesry.snowenglish.util.ServerUrl

/**
 * 本地数据归属（v0.9.1）：Room 中的进度、单词本、统计与待同步队列只属于一个账号。
 * 归属键 = `<规范化服务器地址>\n<用户名>`，记录在 meta 表（[MetaKeys.OWNER_ACCOUNT]）。
 * 登录的账号或服务器与已有归属不同时，先清空本地数据再写入新归属，
 * 避免上一个账号未同步的记录被上传 / 展示在新账号下。纯函数，便于单元测试（AccountOwnerTest）。
 */
object AccountOwner {
    fun key(serverUrl: String, username: String): String =
        "${ServerUrl.normalize(serverUrl)}\n${username.trim()}"

    /** 已有归属且与新账号不同 → 需要清空本地数据；尚未记录归属（首次登录）或同一账号 → 不清空。 */
    fun shouldClearLocalData(storedOwner: String?, newOwner: String): Boolean =
        !storedOwner.isNullOrBlank() && storedOwner != newOwner
}
