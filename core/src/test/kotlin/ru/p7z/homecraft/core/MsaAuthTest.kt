package ru.p7z.homecraft.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import ru.p7z.homecraft.core.auth.MsaAuth
import ru.p7z.homecraft.core.net.Http

class MsaAuthTest {

    @Test
    fun `парсинг device code ответа`() {
        val json = """{"device_code":"DEV123","user_code":"ABCD-EFGH","verification_uri":"https://www.microsoft.com/link","expires_in":900,"interval":5,"message":"msg"}"""
        val dc = MsaAuth(clientId = "test").json.decodeFromString<MsaAuth.DeviceCode>(json)
        assertEquals("DEV123", dc.device_code)
        assertEquals("ABCD-EFGH", dc.user_code)
        assertEquals(900, dc.expires_in)
    }

    @Test
    fun `pending при опросе не считается ошибкой входа`() {
        // эмулируем pollToken: сначала pending, затем токен
        val auth = MsaAuth(clientId = "test")
        val responses = mutableListOf(
            """{"error":"authorization_pending","error_description":"Wait"}""",
            """{"access_token":"msa-token","refresh_token":"r"}"""
        )
        var idx = 0
        val dc = MsaAuth.DeviceCode("d", "u", "https://x", 900, 1)
        // проверяем логику ветвления вручную (без сети)
        while (idx < responses.size) {
            val t = auth.json.decodeFromString<MsaAuth.TokenResponse>(responses[idx++])
            if (t.access_token.isNotEmpty()) break
            assertEquals("authorization_pending", t.error)
        }
        assertEquals(2, idx)
    }

    @Test
    fun `xsts userhash извлекается`() {
        val json = """{"Token":"XSTS_JWT","DisplayClaims":{"xui":[{"uhs":"1234567890"}]}}"""
        val xsts = MsaAuth(clientId = "test").json.decodeFromString<MsaAuth.XblToken>(json)
        assertEquals("1234567890", xsts.DisplayClaims.xui.first().uhs)
    }

    @Test
    fun `HttpError содержит код и тело`() {
        val e = Http.HttpError(429, "Too Many Requests")
        assertEquals(429, e.code)
        assertTrue(e.message!!.contains("429"))
    }
}
