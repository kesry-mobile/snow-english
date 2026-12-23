package com.kesry.snowenglish.data.prefs

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.emptyPreferences
import androidx.datastore.preferences.core.floatPreferencesKey
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import com.kesry.snowenglish.BuildConfig
import com.kesry.snowenglish.data.remote.UserDto
import com.kesry.snowenglish.util.OnlineVoice
import com.kesry.snowenglish.util.TtsMode
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import java.io.IOException

private val Context.dataStore: DataStore<Preferences> by preferencesDataStore(name = "snow_prefs")

/** 应用配置快照（DataStore 持久化）。 */
data class AppPrefs(
    val serverUrl: String = BuildConfig.API_BASE_URL,
    val token: String = "",
    val username: String = "",
    val displayName: String = "",
    val dailyGoal: Int = 20,
    val ttsRate: Float = 1.0f,
    val ttsPitch: Float = 1.0f,
    val ttsMode: TtsMode = TtsMode.AUTO,
    val ttsOnlineVoice: OnlineVoice = OnlineVoice.EDGE_US_FEMALE,
    val ttsSystemVoice: String = "",
    val currentPack: String = "",
) {
    val loggedIn: Boolean get() = token.isNotBlank()
    val nickname: String get() = displayName.ifBlank { username }
}

class UserPrefs(context: Context) {
    private val store = context.applicationContext.dataStore

    private object Keys {
        val SERVER_URL = stringPreferencesKey("server_url")
        val TOKEN = stringPreferencesKey("token")
        val USERNAME = stringPreferencesKey("username")
        val DISPLAY_NAME = stringPreferencesKey("display_name")
        val DAILY_GOAL = intPreferencesKey("daily_goal")
        val TTS_RATE = floatPreferencesKey("tts_rate")
        val TTS_PITCH = floatPreferencesKey("tts_pitch")
        val TTS_MODE = stringPreferencesKey("tts_mode")
        val TTS_ONLINE_VOICE = stringPreferencesKey("tts_online_voice")
        val TTS_SYSTEM_VOICE = stringPreferencesKey("tts_system_voice")
        val CURRENT_PACK = stringPreferencesKey("current_pack")
    }

    val prefs: Flow<AppPrefs> = store.data
        .catch { error ->
            if (error is IOException) emit(emptyPreferences()) else throw error
        }
        .map { values ->
            AppPrefs(
                serverUrl = values[Keys.SERVER_URL]?.takeIf { it.isNotBlank() } ?: BuildConfig.API_BASE_URL,
                token = values[Keys.TOKEN].orEmpty(),
                username = values[Keys.USERNAME].orEmpty(),
                displayName = values[Keys.DISPLAY_NAME].orEmpty(),
                dailyGoal = (values[Keys.DAILY_GOAL] ?: 20).coerceIn(5, 500),
                ttsRate = (values[Keys.TTS_RATE] ?: 1.0f).coerceIn(0.5f, 1.5f),
                ttsPitch = (values[Keys.TTS_PITCH] ?: 1.0f).coerceIn(0.5f, 2.0f),
                ttsMode = TtsMode.parse(values[Keys.TTS_MODE]),
                ttsOnlineVoice = OnlineVoice.parse(values[Keys.TTS_ONLINE_VOICE]),
                ttsSystemVoice = values[Keys.TTS_SYSTEM_VOICE].orEmpty(),
                currentPack = values[Keys.CURRENT_PACK].orEmpty(),
            )
        }

    suspend fun current(): AppPrefs = prefs.first()

    suspend fun setServerUrl(url: String) {
        store.edit { values -> values[Keys.SERVER_URL] = url }
    }

    suspend fun setAuth(token: String, user: UserDto) {
        store.edit { values ->
            values[Keys.TOKEN] = token
            values[Keys.USERNAME] = user.username
            values[Keys.DISPLAY_NAME] = user.displayName.ifBlank { user.username }
            if (user.dailyGoal in 5..500) values[Keys.DAILY_GOAL] = user.dailyGoal
        }
    }

    suspend fun clearAuth() {
        store.edit { values ->
            values.remove(Keys.TOKEN)
            values.remove(Keys.USERNAME)
            values.remove(Keys.DISPLAY_NAME)
        }
    }

    suspend fun setProfile(displayName: String, dailyGoal: Int? = null) {
        store.edit { values ->
            if (displayName.isNotBlank()) values[Keys.DISPLAY_NAME] = displayName
            if (dailyGoal != null && dailyGoal in 5..500) values[Keys.DAILY_GOAL] = dailyGoal
        }
    }

    suspend fun setDailyGoal(goal: Int) {
        store.edit { values -> values[Keys.DAILY_GOAL] = goal.coerceIn(5, 500) }
    }

    suspend fun setTtsRate(rate: Float) {
        store.edit { values -> values[Keys.TTS_RATE] = rate.coerceIn(0.5f, 1.5f) }
    }

    suspend fun setTtsPitch(pitch: Float) {
        store.edit { values -> values[Keys.TTS_PITCH] = pitch.coerceIn(0.5f, 2.0f) }
    }

    suspend fun setTtsMode(mode: TtsMode) {
        store.edit { values -> values[Keys.TTS_MODE] = mode.wire }
    }

    suspend fun setTtsOnlineVoice(voice: OnlineVoice) {
        store.edit { values -> values[Keys.TTS_ONLINE_VOICE] = voice.wire }
    }

    suspend fun setTtsSystemVoice(voiceName: String) {
        store.edit { values -> values[Keys.TTS_SYSTEM_VOICE] = voiceName.trim() }
    }

    suspend fun setCurrentPack(code: String) {
        store.edit { values -> values[Keys.CURRENT_PACK] = code }
    }
}
