package ru.p7z.homecraft.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import ru.p7z.homecraft.core.servers.AddressSelector
import ru.p7z.homecraft.core.servers.ServerAddress

class AddressSelectorTest {
    private val ru = ServerAddress("homecraft.p7z.ru", 25565, label = "Прямой IP", note = "из РФ")
    private val tunnel = ServerAddress("vivo-figurine.tun.ply.gg", 34050, label = "Playit-туннель", note = "не из РФ")

    @Test
    fun `выбирается первый доступный`() {
        val (picked, results) = AddressSelector.pick(
            listOf(ru, tunnel),
            connector = { host, _, _ -> host == "homecraft.p7z.ru" }
        )
        assertEquals(ru, picked)
        assertEquals(listOf(true, false), results.map { it.second })
    }

    @Test
    fun `недоступен первый - берётся второй`() {
        val (picked, results) = AddressSelector.pick(
            listOf(ru, tunnel),
            connector = { host, _, _ -> host == "vivo-figurine.tun.ply.gg" }
        )
        assertEquals(tunnel, picked)
        assertFalse(results[0].second)
        assertTrue(results[1].second)
    }

    @Test
    fun `ничего не доступно - null`() {
        val (picked, _) = AddressSelector.pick(listOf(ru, tunnel), connector = { _, _, _ -> false })
        assertNull(picked)
    }

    @Test
    fun `пустой список - null`() {
        val (picked, _) = AddressSelector.pick(emptyList())
        assertNull(picked)
    }
}
