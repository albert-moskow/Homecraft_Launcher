package ru.p7z.homecraft.core.auth

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import ru.p7z.homecraft.core.net.Http
import java.io.IOException

/**
 * Microsoft OAuth (device code flow) → Xbox Live → XSTS → Minecraft-сервисы.
 * Эндпоинты публично документированы (Microsoft identity platform, wiki.vg).
 */
class MsaAuth(
    private val http: Http = Http(),
    private val clientId: String,
    private val scope: String = "XboxLive.signin offline_access"
) {
    @Serializable
    data class DeviceCode(val device_code: String, val user_code: String, val verification_uri: String, val expires_in: Int = 900, val interval: Int = 5)

    @Serializable
    data class TokenResponse(val access_token: String = "", val refresh_token: String = "", val error: String = "", val error_description: String = "")

    @Serializable
    data class XblToken(val Token: String, val DisplayClaims: XblClaims)

    @Serializable
    data class XblClaims(val xui: List<Xui>)

    @Serializable
    data class Xui(val uhs: String)

    data class MinecraftSession(val accessToken: String, val uuid: String, val name: String)

    class AuthError(message: String) : IOException(message)

    val json = Json { ignoreUnknownKeys = true }

    /** Шаг 1: запрос device code — пользователю показать user_code и verification_uri. */
    fun requestDeviceCode(): DeviceCode {
        val resp = http.postForm(
            "https://login.microsoftonline.com/consumers/oauth2/v2.0/devicecode",
            mapOf("client_id" to clientId, "scope" to scope)
        )
        return json.decodeFromString(resp)
    }

    /** Шаг 2: опрос токена (вызывать раз в interval секунд, пока не вернётся access_token). */
    fun pollToken(deviceCode: DeviceCode): TokenResponse {
        val resp = http.postForm(
            "https://login.microsoftonline.com/consumers/oauth2/v2.0/token",
            mapOf(
                "client_id" to clientId,
                "grant_type" to "urn:ietf:params:oauth:grant-type:device_code",
                "device_code" to deviceCode.device_code
            )
        )
        return json.decodeFromString(resp)
    }

    /** Шаг 3: XBL-аутентификация по Microsoft-токену. */
    fun xblAuthenticate(msaToken: String): XblToken {
        val body = """{"Properties":{"AuthMethod":"RPS","SiteName":"user.auth.xboxlive.com","RpsTicket":"d=$msaToken"},"RelyingParty":"http://auth.xboxlive.com","TokenType":"JWT"}"""
        return json.decodeFromString(http.postJson("https://user.auth.xboxlive.com/user/authenticate", body))
    }

    /** Шаг 4: XSTS-токен с relying party Minecraft-сервисов. */
    fun xstsAuthenticate(xblToken: XblToken): XblToken {
        val body = """{"Properties":{"SandboxId":"RETAIL","UserTokens":["${xblToken.Token}"]},"RelyingParty":"rp://api.minecraftservices.com/","TokenType":"JWT"}"""
        return json.decodeFromString(http.postJson("https://xsts.auth.xboxlive.com/xsts/authorize", body))
    }

    /** Шаг 5: обмен XSTS на Minecraft access token + профиль. */
    fun minecraftLogin(xsts: XblToken): MinecraftSession {
        val uhs = xsts.DisplayClaims.xui.firstOrNull()?.uhs ?: throw AuthError("XSTS без userhash")
        val resp = http.postJson(
            "https://api.minecraftservices.com/authentication/login_with_xbox",
            """{"identityToken":"XBL3.0 x=$uhs;${xsts.Token}"}"""
        )
        @Serializable
        data class McResp(val access_token: String)
        val access = json.decodeFromString<McResp>(resp).access_token
        val profileJson = http.get(
            "https://api.minecraftservices.com/minecraft/profile",
            mapOf("Authorization" to "Bearer $access")
        )
        @Serializable
        data class Profile(val id: String, val name: String)
        val profile = json.decodeFromString<Profile>(profileJson)
        return MinecraftSession(access, profile.id, profile.name)
    }

    /** Полный цикл: device code → poll до успеха → профиль. Колбэк — для показа user_code. */
    fun loginInteractive(
        onUserCode: (DeviceCode) -> Unit,
        onAttempt: (Int) -> Unit = {},
        pollDelayMs: Long = 3000,
        maxAttempts: Int = 100,
        sleeper: (Long) -> Unit = { Thread.sleep(it) }
    ): MinecraftSession {
        val dc = requestDeviceCode()
        onUserCode(dc)
        for (i in 1..maxAttempts) {
            onAttempt(i)
            sleeper(pollDelayMs)
            val t = pollToken(dc)
            when {
                t.access_token.isNotEmpty() -> {
                    val xbl = xblAuthenticate(t.access_token)
                    val xsts = xstsAuthenticate(xbl)
                    return minecraftLogin(xsts)
                }
                t.error == "authorization_pending" -> continue
                t.error == "slow_down" -> { sleeper(pollDelayMs); continue }
                else -> throw AuthError("Microsoft OAuth: ${t.error} ${t.error_description}")
            }
        }
        throw AuthError("Время ожидания входа истекло (device code истёк)")
    }
}
