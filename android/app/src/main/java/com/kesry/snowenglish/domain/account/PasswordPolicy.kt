package com.kesry.snowenglish.domain.account

/** 修改密码表单的客户端校验（v0.9.1）。规则与服务端一致：新密码 8–128 位。纯函数，便于单元测试。 */
object PasswordPolicy {
    const val MIN_LENGTH: Int = 8
    const val MAX_LENGTH: Int = 128

    /**
     * 校验修改密码的输入；返回可直接展示的中文提示，null 表示通过。
     * 不对密码做 trim（密码中的空格是有意输入的字符）。
     */
    fun validateChange(currentPassword: String, newPassword: String, confirmPassword: String): String? {
        if (currentPassword.isEmpty()) return "请输入当前密码"
        if (newPassword.isEmpty()) return "请输入新密码"
        if (newPassword.length < MIN_LENGTH || newPassword.length > MAX_LENGTH) {
            return "新密码长度需为 $MIN_LENGTH–$MAX_LENGTH 位"
        }
        if (confirmPassword.isEmpty()) return "请再次输入新密码"
        if (newPassword != confirmPassword) return "两次输入的新密码不一致"
        return null
    }
}
