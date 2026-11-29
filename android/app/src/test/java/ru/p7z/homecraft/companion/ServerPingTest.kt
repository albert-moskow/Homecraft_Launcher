package ru.p7z.homecraft.companion

import java.io.DataInputStream
import java.net.InetAddress
import java.net.ServerSocket
import kotlin.concurrent.thread
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Тесты без телефона: поднимаем локальный сервер, который говорит по протоколу
 * Minecraft-статуса, и проверяем, что приложение правильно его понимает.
 */
class ServerPingTest {

    @Test
    fun readsStatusFromLocalServer() {
        ServerSocket(0, 1, InetAddress.getByName("127.0.0.1")).use { server ->
            val port = server.localPort
            val worker = thread {
                server.accept().use { socket ->
                    val input = DataInputStream(socket.getInputStream())
                    // Клиент посылает два пакета: handshake и запрос статуса.
                    repeat(2) { readPacket(input) }
                    val json = """{"version":{"name":"1.21.1"},"players":{"online":3,"max":20},"description":{"text":"Homecraft","extra":[{"text":" | тест"}]}}"""
                    val jsonBytes = json.toByteArray()
                    // Длина строки в протоколе — в байтах, а не в символах: кириллица
                    // в UTF-8 занимает два байта, и на этом легко обрезать ответ.
                    val payload = byteArrayOf(0) + varInt(jsonBytes.size) + jsonBytes
                    socket.getOutputStream().apply {
                        write(varInt(payload.size))
                        write(payload)
                        flush()
                    }
                }
            }
            val result = ServerPing.check("127.0.0.1:$port")
            assertTrue("ожидался ответ сервера, получено: ${result.error}", result.reachable)
            assertEquals(3, result.online)
            assertEquals(20, result.max)
            assertEquals("1.21.1", result.version)
            assertEquals("Homecraft | тест", result.motd)
            worker.join(3000)
        }
    }

    @Test
    fun reportsClosedPortAsUnreachable() {
        val socket = ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))
        val port = socket.localPort
        socket.close()
        val result = ServerPing.check("127.0.0.1:$port")
        assertFalse(result.reachable)
        assertTrue("ошибка должна быть понятной: ${result.error}", result.error.isNotEmpty())
    }

    @Test
    fun rejectsMalformedAddress() {
        val result = ServerPing.check("home craft/../x")
        assertFalse(result.reachable)
        assertTrue(result.error.startsWith("Некорректный адрес"))
    }

    private fun readPacket(input: DataInputStream) {
        var length = 0
        var shift = 0
        while (true) {
            val b = input.readUnsignedByte()
            length = length or (b and 0x7F shl shift)
            if (b and 0x80 == 0) break
            shift += 7
        }
        repeat(length) { input.readUnsignedByte() }
    }

    private fun varInt(value: Int): ByteArray {
        var v = value
        val out = ArrayList<Byte>()
        while (true) {
            if (v and 0x7F.inv() == 0) {
                out.add(v.toByte())
                return out.toByteArray()
            }
            out.add((v and 0x7F or 0x80).toByte())
            v = v ushr 7
        }
    }
}
