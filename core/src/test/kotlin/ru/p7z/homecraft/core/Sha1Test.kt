package ru.p7z.homecraft.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import ru.p7z.homecraft.core.net.Downloader

class Sha1Test {
    @get:Rule
    val tmp = TemporaryFolder()

    @Test
    fun `sha1 строки`() {
        assertEquals("a9993e364706816aba3e25717850c26c9cd0d89d", Downloader.sha1("abc".toByteArray()))
    }

    @Test
    fun `sha1 файла`() {
        val f = tmp.newFile("a.txt")
        f.writeText("hello")
        assertEquals("aaf4c61ddcc5e8a2dabede0f3b482cd9aea9434d", Downloader.sha1(f))
    }

    @Test
    fun `разные данные - разные хеши`() {
        assertFalse(Downloader.sha1("a".toByteArray()) == Downloader.sha1("b".toByteArray()))
        assertNotNull(Downloader.sha1("x".toByteArray()))
        assertTrue(Downloader.sha1("x".toByteArray()).length == 40)
    }
}
