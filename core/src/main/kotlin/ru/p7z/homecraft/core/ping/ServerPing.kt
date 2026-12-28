package ru.p7z.homecraft.core.ping

import java.io.ByteArrayOutputStream
import java.io.DataInputStream
import java.io.DataOutputStream
import kotlinx.serialization.json.Json
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket

/**
 * Проверка статуса Minecraft Java Edition: TCP + handshake + status request.
 * Протокол: https://wiki.vg/Protocol#Status (handshake 0x00, next state 1).
 */
object VarInt {
    fun write(out: DataOutputStream, value: Int) {
        var v = value
        while (true) {
            if (v and 0x7F.inv() == 0) {
                out.writeByte(v)
                return
            }
            out.writeByte((v and 0x7F) or 0x80)
            v = v ushr 7
        }
    }

    fun read(input: DataInputStream): Int {
        var result = 0
        var shift = 0
        while (true) {
            val b = input.readByte().toInt()
            result = result or ((b and 0x7F) shl shift)
            if (b and 0x80 == 0) return result
            shift += 7
            if (shift > 28) throw IOException("VarInt слишком длинный")
        }
    }

    fun encode(value: Int): ByteArray {
        val out = ByteArrayOutputStream()
        val dos = DataOutputStream(out)
        write(dos, value)
        return out.toByteArray()
    }
}

data class ServerStatus(
    val versionName: String,
    val protocol: Int,
    val playersOnline: Int,
    val playersMax: Int,
    val motd: String,
    val online: Boolean
)

class ServerPing(
    private val connectTimeoutMs: Int = 5000,
    private val readTimeoutMs: Int = 5000
) {
    /** Собрать тело handshake-пакета (для тестов байтовый состав фиксируем). */
    fun handshakeBytes(host: String, port: Int, protocolVersion: Int = -1, nextState: Int = 1): ByteArray {
        val bos = ByteArrayOutputStream()
        val body = DataOutputStream(bos)
        body.writeByte(0x00)               // packet id: handshake
        VarInt.write(body, protocolVersion)
        VarInt.write(body, host.length)
        body.write(host.toByteArray(Charsets.UTF_8))
        body.writeShort(port)
        VarInt.write(body, nextState)
        val bos2 = ByteArrayOutputStream()
        val frame = DataOutputStream(bos2)
        VarInt.write(frame, bos.size())
        frame.write(bos.toByteArray())
        return bos2.toByteArray()
    }

    /** TCP-доступность (без протокола игры). */
    fun isReachable(host: String, port: Int): Boolean = try {
        Socket().use { s ->
            s.connect(InetSocketAddress(host, port), connectTimeoutMs)
            true
        }
    } catch (e: Exception) {
        false
    }

    /** Полный ping-запрос с разбором статуса. Бросает IOException при недоступности. */
    fun ping(host: String, port: Int): ServerStatus {
        Socket().use { socket ->
            socket.tcpNoDelay = true
            socket.connect(InetSocketAddress(host, port), connectTimeoutMs)
            socket.soTimeout = readTimeoutMs
            val out = DataOutputStream(socket.getOutputStream())
            out.write(handshakeBytes(host, port))
            val req = ByteArrayOutputStream()
            val reqBody = DataOutputStream(req)
            reqBody.writeByte(0x00)          // packet id: status request
            VarInt.write(out, req.size())
            out.write(req.toByteArray())
            out.flush()

            val input = DataInputStream(socket.getInputStream())
            VarInt.read(input)               // длина пакета — не проверяем, читаем по структуре
            val packetId = VarInt.read(input)
            if (packetId != 0x00) throw IOException("Неожиданный id пакета статуса: $packetId")
            val strLen = VarInt.read(input)
            val json = ByteArray(strLen)
            input.readFully(json)
            return parseStatus(String(json, Charsets.UTF_8))
        }
    }

    fun parseStatus(json: String): ServerStatus {
        val obj = Json { ignoreUnknownKeys = true }.decodeFromString(
            StatusJson.serializer(), json
        )
        val motdText = obj.description?.let { renderText(it) } ?: ""
        return ServerStatus(
            versionName = obj.version?.name ?: "?",
            protocol = obj.version?.protocol ?: 0,
            playersOnline = obj.players?.online ?: 0,
            playersMax = obj.players?.max ?: 0,
            motd = motdText,
            online = true
        )
    }

    /** MOTD бывает строкой или {"text":..., "extra":[...]} — собираем плоский текст без §-кодов. */
    private fun renderText(el: kotlinx.serialization.json.JsonElement): String {
        val raw = when (el) {
            is kotlinx.serialization.json.JsonPrimitive -> el.content
            is kotlinx.serialization.json.JsonObject -> {
                val own = el["text"]?.let {
                    (it as? kotlinx.serialization.json.JsonPrimitive)?.content ?: ""
                } ?: ""
                val extra = el["extra"]?.let {
                    (it as? kotlinx.serialization.json.JsonArray)?.joinToString("") { e -> renderText(e) } ?: ""
                } ?: ""
                own + extra
            }
            else -> ""
        }
        return raw.replace(Regex("§[0-9a-fk-orA-FK-OR]"), "")
    }
}

@kotlinx.serialization.Serializable
internal data class StatusJson(
    val version: VersionJson? = null,
    val players: PlayersJson? = null,
    val description: kotlinx.serialization.json.JsonElement? = null
)

@kotlinx.serialization.Serializable
internal data class VersionJson(val name: String = "?", val protocol: Int = 0)

@kotlinx.serialization.Serializable
internal data class PlayersJson(val online: Int = 0, val max: Int = 0)
