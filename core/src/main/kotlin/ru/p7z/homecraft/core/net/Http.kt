package ru.p7z.homecraft.core.net

import java.io.BufferedReader
import java.io.IOException
import java.io.InputStreamReader
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

/**
 * Минимальный HTTP-клиент на HttpURLConnection (без внешних зависимостей).
 */
class Http(
    private val connectTimeout: Int = 15_000,
    private val readTimeout: Int = 30_000
) {
    class HttpError(val code: Int, val body: String) :
        IOException("HTTP $code: ${body.take(200)}")

    fun get(url: String, headers: Map<String, String> = emptyMap()): String {
        val conn = open(url, "GET", headers)
        return readResponse(conn)
    }

    fun postForm(url: String, params: Map<String, String>): String {
        val body = params.entries.joinToString("&") {
            "${URLEncoder.encode(it.key, "UTF-8")}=${URLEncoder.encode(it.value, "UTF-8")}"
        }
        val conn = open(url, "POST", mapOf("Content-Type" to "application/x-www-form-urlencoded"))
        conn.doOutput = true
        conn.outputStream.use { it.write(body.toByteArray(Charsets.UTF_8)) }
        return readResponse(conn)
    }

    fun postJson(url: String, json: String, headers: Map<String, String> = emptyMap()): String {
        val conn = open(url, "POST", headers + mapOf("Content-Type" to "application/json; charset=utf-8"))
        conn.doOutput = true
        conn.outputStream.use { it.write(json.toByteArray(Charsets.UTF_8)) }
        return readResponse(conn)
    }

    private fun open(url: String, method: String, headers: Map<String, String>): HttpURLConnection {
        val conn = URL(url).openConnection() as HttpURLConnection
        conn.requestMethod = method
        conn.connectTimeout = connectTimeout
        conn.readTimeout = readTimeout
        headers.forEach { (k, v) -> conn.setRequestProperty(k, v) }
        return conn
    }

    private fun readResponse(conn: HttpURLConnection): String {
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val body = stream?.let {
            BufferedReader(InputStreamReader(it, Charsets.UTF_8)).use { r -> r.readText() }
        } ?: ""
        if (code !in 200..299) throw HttpError(code, body)
        return body
    }
}
