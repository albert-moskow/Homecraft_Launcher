package ru.p7z.homecraft.companion

import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.DataInputStream
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URL
import javax.net.ssl.HttpsURLConnection

/**
 * Проверка сервера так, как это делает сам клиент Minecraft: TCP-подключение и
 * запрос статуса по протоколу Java Edition. Для международного адреса порт
 * приходит из DNS SRV-записи, поэтому вручную его никто не вводит.
 */
data class PingResult(
    val reachable: Boolean,
    val host: String = "",
    val port: Int = 25565,
    val online: Int = 0,
    val max: Int = 0,
    val version: String = "",
    val motd: String = "",
    val error: String = "",
)

object ServerPing {

    private const val PROTOCOL = 767 // 1.21.1
    private const val TIMEOUT_MS = 6000

    fun check(address: String): PingResult {
        val (host, port) = split(address)
            ?: return PingResult(false, error = "Некорректный адрес: $address")
        // Сначала прямой адрес: так отвечает большинство серверов и не нужен DNS-запрос.
        val direct = runCatching { ping(host, port) }
        direct.getOrNull()?.let { return it }
        if (port == 25565) {
            val endpoint = resolveSrv(host, port)
            if (endpoint != host to port) {
                return runCatching { ping(endpoint.first, endpoint.second) }.getOrElse {
                    PingResult(false, host, port, error = describe(it))
                }
            }
        }
        return PingResult(false, host, port, error = describe(direct.exceptionOrNull()!!))
    }

    private fun describe(err: Throwable): String = when (err) {
        is java.net.SocketTimeoutException -> "нет ответа за ${TIMEOUT_MS / 1000} с"
        is java.net.UnknownHostException -> "адрес не находится в DNS"
        is java.net.ConnectException -> "порт закрыт или сервер выключен"
        else -> err.message ?: err::class.java.simpleName
    }

    private fun split(address: String): Pair<String, Int>? {
        val trimmed = address.trim()
        if (trimmed.isEmpty() || trimmed.any { it in " \t/\\" }) return null
        val colon = trimmed.lastIndexOf(':')
        if (colon < 0) return trimmed to 25565
        val host = trimmed.substring(0, colon)
        val port = trimmed.substring(colon + 1).toIntOrNull() ?: return null
        return host to port
    }

    /** Порт из SRV, если он там есть; иначе исходный адрес как есть. */
    private fun resolveSrv(host: String, port: Int): Pair<String, Int> {
        if (port != 25565 || host.count { it == '.' } < 1) return host to port
        return runCatching {
            val query = "_minecraft._tcp.$host"
            val url = URL("https://cloudflare-dns.com/dns-query?name=$query&type=SRV")
            val connection = url.openConnection() as HttpsURLConnection
            connection.setRequestProperty("Accept", "application/dns-json")
            connection.connectTimeout = TIMEOUT_MS
            connection.readTimeout = TIMEOUT_MS
            val body = connection.inputStream.use { it.readBytes().decodeToString() }
            val answers: JSONArray = JSONObject(body).optJSONArray("Answer") ?: return@runCatching host to port
            for (i in 0 until answers.length()) {
                val data = answers.optJSONObject(i)?.optString("data").orEmpty().trim()
                val parts = data.split(' ')
                if (parts.size == 4) {
                    val target = parts[3].trimEnd('.')
                    val port = parts[2].toIntOrNull()
                    if (target.isNotEmpty() && port != null) return@runCatching target to port
                }
            }
            host to port
        }.getOrDefault(host to port)
    }

    private fun ping(host: String, port: Int): PingResult {
        Socket().use { socket ->
            socket.connect(InetSocketAddress(host, port), TIMEOUT_MS)
            socket.soTimeout = TIMEOUT_MS
            socket.getOutputStream().write(handshake(host, port))
            socket.getOutputStream().write(packet(0x00))
            socket.getOutputStream().flush()

            val input = DataInputStream(socket.getInputStream())
            val length = readVarInt(input)
            if (length <= 0 || length > 1 shl 21) throw IllegalStateException("странный ответ сервера")
            val payload = ByteArray(length)
            input.readFully(payload)
            val json = JSONObject(statusJson(payload))
            val players = json.optJSONObject("players")
            return PingResult(
                reachable = true,
                host = host,
                port = port,
                online = players?.optInt("online") ?: 0,
                max = players?.optInt("max") ?: 0,
                version = json.optJSONObject("version")?.optString("name").orEmpty(),
                motd = motd(json.opt("description")),
            )
        }
    }

    private fun handshake(host: String, port: Int): ByteArray {
        val out = ByteArrayOutputStream()
        out.write(varInt(0x00))       // packet id: handshake
        out.write(varInt(PROTOCOL))   // protocol 1.21.1
        out.write(varInt(host.length))
        out.write(host.toByteArray())
        out.write(port shr 8 and 0xFF) // port, unsigned short
        out.write(port and 0xFF)
        out.write(varInt(1))          // next state: status
        return packet(out.toByteArray())
    }

    private fun packet(payload: ByteArray): ByteArray {
        val out = ByteArrayOutputStream()
        out.write(varInt(payload.size))
        out.write(payload)
        return out.toByteArray()
    }

    private fun packet(id: Int, vararg fields: ByteArray = emptyArray()): ByteArray {
        val out = ByteArrayOutputStream()
        out.write(varInt(id))
        fields.forEach { out.write(it) }
        return packet(out.toByteArray())
    }

    private fun varInt(value: Int): ByteArray {
        val out = ByteArrayOutputStream()
        var v = value
        while (true) {
            if (v and 0x7F.inv() == 0) {
                out.write(v)
                return out.toByteArray()
            }
            out.write(v and 0x7F or 0x80)
            v = v ushr 7
        }
    }

    private fun readVarInt(input: DataInputStream): Int {
        var result = 0
        var shift = 0
        while (true) {
            val b = input.readUnsignedByte()
            result = result or (b and 0x7F shl shift)
            if (b and 0x80 == 0) return result
            shift += 7
            if (shift > 35) throw IllegalStateException("некорректный VarInt")
        }
    }

    private fun varIntAt(buffer: ByteArray, start: Int): Pair<Int, Int> {
        var index = start
        var shift = 0
        var value = 0
        while (index < buffer.size) {
            val b = buffer[index++].toInt() and 0xFF
            value = value or (b and 0x7F shl shift)
            if (b and 0x80 == 0) break
            shift += 7
            if (shift > 35) break
        }
        return value to index
    }

    /**
     * Ответ на запрос статуса: [packet id][VarInt-длина строки][JSON].
     * Идентификатор пакета пропускаем — иначе его нулевой байт читается как
     * «длина строки 0» и JSON теряется.
     */
    private fun statusJson(payload: ByteArray): String {
        val (_, afterId) = varIntAt(payload, 0)
        val (length, start) = varIntAt(payload, afterId)
        val end = minOf(payload.size, start + length)
        if (length <= 0 || start >= payload.size) return "{}"
        return payload.copyOfRange(start, end).decodeToString()
    }

    private fun motd(description: Any?): String =
        rawMotd(description).replace(Regex("§[0-9a-zA-Z]"), "").trim()

    // Склейка фрагментов MOTD без обрезки пробелов: пробел между «Homecraft» и «|»
    // принадлежит тексту, а не форматированию. Обрезаем только итоговую строку.
    private fun rawMotd(description: Any?): String = when (description) {
        is String -> description
        is JSONObject -> buildString {
            append(description.optString("text"))
            val extra = description.optJSONArray("extra")
            if (extra != null) {
                for (i in 0 until extra.length()) append(rawMotd(extra.opt(i)))
            }
        }
        else -> ""
    }
}
