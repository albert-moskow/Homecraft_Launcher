package ru.p7z.homecraft.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import ru.p7z.homecraft.core.ping.ServerPing
import ru.p7z.homecraft.core.ping.VarInt
import java.io.ByteArrayInputStream
import java.io.DataInputStream
import java.io.IOException

class ServerPingTest {

    @Test
    fun `varint кодирование`() {
        fun bytes(v: Int) = VarInt.encode(v).joinToString(",") { (it.toInt() and 0xFF).toString() }
        assertEquals("0", bytes(0))
        assertEquals("127", bytes(127))
        assertEquals("128,1", bytes(128))
        assertEquals("255,1", bytes(255))
        assertEquals("129,128,128,1", bytes(2097153))
    }

    @Test
    fun `varint чтение туда-обратно`() {
        for (v in intArrayOf(0, 1, 127, 128, 300, 65535, 2097153, Int.MAX_VALUE / 2)) {
            val input = DataInputStream(ByteArrayInputStream(VarInt.encode(v)))
            assertEquals(v, VarInt.read(input))
        }
    }

    @Test(expected = IOException::class)
    fun `varint длиннее 5 байт - ошибка`() {
        val input = DataInputStream(ByteArrayInputStream(byteArrayOf(0x80.toByte(), 0x80.toByte(), 0x80.toByte(), 0x80.toByte(), 0x80.toByte(), 0x80.toByte())))
        VarInt.read(input)
    }

    @Test
    fun `handshake байты`() {
        val ping = ServerPing()
        val bytes = ping.handshakeBytes("homecraft.p7z.ru", 25565)
        // [0]=длина, [1]=id 0x00, [2..6]=varint(-1), [7]=длина хоста, [8..]=хост, порт, nextstate
        assertEquals(0x00, bytes[1].toInt())
        assertEquals("homecraft.p7z.ru".length, bytes[7].toInt())
        val host = String(bytes.copyOfRange(8, 8 + "homecraft.p7z.ru".length))
        assertEquals("homecraft.p7z.ru", host)
        val next = bytes[bytes.size - 1].toInt()
        assertEquals(1, next)
    }

    @Test
    fun `парсинг статуса`() {
        val json = """
        {"version":{"name":"1.21.1","protocol":767},
         "players":{"online":3,"max":20},
         "description":{"text":"Homecraft","extra":[{"text":"| NeoForge","color":"aqua"}]}}
        """.trimIndent()
        val status = ServerPing().parseStatus(json)
        assertEquals("1.21.1", status.versionName)
        assertEquals(767, status.protocol)
        assertEquals(3, status.playersOnline)
        assertEquals(20, status.playersMax)
        assertEquals("Homecraft| NeoForge", status.motd)
        assertTrue(status.online)
    }

    @Test
    fun `парсинг motd строкой`() {
        val status = ServerPing().parseStatus("""{"version":{"name":"1.21.1"},"description":"Простой MOTD"}""")
        assertEquals("Простой MOTD", status.motd)
    }

    @Test
    fun `motd с цветовыми кодами - коды вычищаются`() {
        val json = """{"version":{"name":"1.21.1"},"description":{"text":"§6Homecraft §8| §7Ламповое выживание"}}"""
        val status = ServerPing().parseStatus(json)
        assertEquals("Homecraft | Ламповое выживание", status.motd)
    }

    @Test
    fun `пустой статус не роняет парсер`() {
        val status = ServerPing().parseStatus("""{"version":null,"players":null}""")
        assertEquals(0, status.playersOnline)
    }
}
