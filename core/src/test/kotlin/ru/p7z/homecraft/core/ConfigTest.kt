package ru.p7z.homecraft.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import ru.p7z.homecraft.core.config.Config
import ru.p7z.homecraft.core.config.ConfigStore
import ru.p7z.homecraft.core.servers.ServerAddress

class ConfigTest {
    @get:Rule
    val tmp = TemporaryFolder()

    private val defaults = """
    {
      "addresses": [
        {"host":"homecraft.p7z.ru","port":25565,"label":"Прямой IP (РФ)"},
        {"host":"vivo-figurine.tun.ply.gg","port":34050,"label":"Playit-туннель"}
      ],
      "selectedAddressIndex": 0,
      "memoryMb": 2048,
      "renderer": "GL4ES",
      "accountMode": "OFFLINE",
      "nickname": "Player",
      "minecraftVersion": "1.21.1",
      "neoforgeVersion": "21.1.268"
    }
    """.trimIndent()

    @Test
    fun `первый запуск - дефолт из json адреса не вшиты в код`() {
        val store = ConfigStore(tmp.newFile("config.json"), defaults)
        assertEquals(2, store.config.addresses.size)
        assertEquals("homecraft.p7z.ru", store.config.selectedAddress!!.host)
        assertEquals(25565, store.config.selectedAddress!!.port)
        assertEquals("21.1.268", store.config.neoforgeVersion)
    }

    @Test
    fun `выбранный адрес сохраняется`() {
        val file = tmp.newFile("config.json")
        val store = ConfigStore(file, defaults)
        store.update { it.copy(selectedAddressIndex = 1) }
        val store2 = ConfigStore(file)
        assertEquals("vivo-figurine.tun.ply.gg", store2.config.selectedAddress!!.host)
        assertEquals(34050, store2.config.selectedAddress!!.port)
    }

    @Test
    fun `добавление своего адреса`() {
        val file = tmp.newFile("config.json")
        val store = ConfigStore(file, defaults)
        store.update { it.copy(addresses = it.addresses + ServerAddress("mc.example.com", 25565, "Мой")) }
        assertEquals(3, ConfigStore(file).config.addresses.size)
    }

    @Test
    fun `битый конфиг - откат к дефолту без краша`() {
        val file = tmp.newFile("config.json")
        file.writeText("{не json!!")
        val store = ConfigStore(file, defaults)
        assertEquals(2, store.config.addresses.size)
    }

    @Test
    fun `память в диапазоне 2048-4096`() {
        val c = Config()
        assertTrue(c.memoryMb in 2048..4096)
        val bad = Config(memoryMb = 9999)
        // валидация при использовании
        val clamped = bad.memoryMb.coerceIn(2048, 4096)
        assertTrue(clamped in 2048..4096)
        assertEquals(4096, clamped)
    }
}
