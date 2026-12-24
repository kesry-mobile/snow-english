package com.kesry.snowenglish

import com.kesry.snowenglish.data.remote.ChangePasswordRequest
import com.kesry.snowenglish.data.repo.AccountOwner
import com.kesry.snowenglish.domain.account.PasswordPolicy
import com.kesry.snowenglish.util.AppJson
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** v0.9.1：本地数据归属键（服务器地址 + 用户名）的构造与比较。 */
class AccountOwnerTest {
    @Test
    fun key_normalizesServerUrlAndTrimsUsername() {
        assertEquals("http://192.168.1.10:8080\nalice", AccountOwner.key("http://192.168.1.10:8080", "alice"))
        assertEquals("http://192.168.1.10:8080\nalice", AccountOwner.key(" http://192.168.1.10:8080/api/v1/ ", "  alice "))
        assertEquals("http://192.168.1.10:8080\nalice", AccountOwner.key("192.168.1.10:8080", "alice"))
    }

    @Test
    fun key_differsBetweenServersAndUsernames() {
        val alice = AccountOwner.key("http://a.example:8080", "alice")
        assertNotEquals(alice, AccountOwner.key("http://a.example:8080", "bob"))
        assertNotEquals(alice, AccountOwner.key("http://b.example:8080", "alice"))
        assertEquals(alice, AccountOwner.key("http://a.example:8080/", "alice"))
    }

    @Test
    fun shouldClearLocalData_onlyWhenAStoredOwnerDiffers() {
        val owner = AccountOwner.key("http://a.example:8080", "alice")
        // 首次登录（升级后尚无归属）与同一账号：不清空
        assertFalse(AccountOwner.shouldClearLocalData(null, owner))
        assertFalse(AccountOwner.shouldClearLocalData("", owner))
        assertFalse(AccountOwner.shouldClearLocalData("   ", owner))
        assertFalse(AccountOwner.shouldClearLocalData(owner, owner))
        // 换了账号或换了服务器：清空
        assertTrue(AccountOwner.shouldClearLocalData(AccountOwner.key("http://a.example:8080", "bob"), owner))
        assertTrue(AccountOwner.shouldClearLocalData(AccountOwner.key("http://b.example:8080", "alice"), owner))
    }
}

/** v0.9.1：修改密码的客户端校验与请求体字段名。 */
class PasswordPolicyTest {
    private val valid = "correct-horse"

    @Test
    fun validateChange_acceptsMatchingValidInput() {
        assertNull(PasswordPolicy.validateChange("old-pass-123", valid, valid))
    }

    @Test
    fun validateChange_requiresEveryField() {
        assertEquals("请输入当前密码", PasswordPolicy.validateChange("", valid, valid))
        assertEquals("请输入新密码", PasswordPolicy.validateChange("old-pass-123", "", ""))
        assertEquals("请再次输入新密码", PasswordPolicy.validateChange("old-pass-123", valid, ""))
    }

    @Test
    fun validateChange_enforcesServerLengthRule() {
        assertEquals("新密码长度需为 8–128 位", PasswordPolicy.validateChange("old-pass-123", "short-7", "short-7"))
        assertNull(PasswordPolicy.validateChange("old-pass-123", "eight-77", "eight-77"))
        val max = "x".repeat(128)
        assertNull(PasswordPolicy.validateChange("old-pass-123", max, max))
        assertEquals("新密码长度需为 8–128 位", PasswordPolicy.validateChange("old-pass-123", max + "x", max + "x"))
    }

    @Test
    fun validateChange_requiresConfirmToMatch() {
        assertEquals("两次输入的新密码不一致", PasswordPolicy.validateChange("old-pass-123", valid, "correct-horsE"))
        // 密码不 trim：首尾空格是有意输入的字符
        assertEquals("两次输入的新密码不一致", PasswordPolicy.validateChange("old-pass-123", "$valid ", valid))
    }

    @Test
    fun changePasswordRequest_usesApiFieldNames() {
        val current = "current-pass-123"
        val encoded: JsonObject = AppJson.instance.parseToJsonElement(
            AppJson.instance.encodeToString(ChangePasswordRequest(currentPassword = current, newPassword = valid)),
        ).jsonObject
        assertEquals(current, encoded["currentPassword"]!!.jsonPrimitive.content)
        assertEquals(valid, encoded["newPassword"]!!.jsonPrimitive.content)
        assertEquals(setOf("currentPassword", "newPassword"), encoded.keys)
    }
}
