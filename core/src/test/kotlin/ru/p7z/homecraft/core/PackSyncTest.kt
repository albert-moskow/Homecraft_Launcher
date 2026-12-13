package ru.p7z.homecraft.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import ru.p7z.homecraft.core.net.Downloader
import ru.p7z.homecraft.core.model.SyncAction
import ru.p7z.homecraft.core.pack.PackParser
import ru.p7z.homecraft.core.pack.PackSync

class PackSyncTest {
    @get:Rule
    val tmp = TemporaryFolder()

    private val modsDir by lazy { tmp.newFolder("mods") }

    private fun pack(vararg files: String, version: String = "v1") = buildString {
        append("""{"version":"$version","files":[""")
        append(files.joinToString(","))
        append("]}")
    }

    private fun fileJson(path: String, sha1: String, side: String = "client", url: String = "http://example/$path") =
        """{"path":"$path","url":"$url","sha1":"$sha1","size":5,"side":"$side"}"""

    private fun writeJar(name: String, content: String) {
        java.io.File(modsDir, name).writeText(content)
    }

    @Test
    fun `валидный pack json парсится`() {
        val pack = PackParser.parse(
            """{"files":[{"path":"sodium.jar","url":"u","sha1":"abc","size":1,"side":"client"}],"version":"2024.1"}"""
        )
        assertEquals("2024.1", pack.version)
        assertEquals(1, pack.files.size)
        assertEquals("client", pack.files[0].side)
    }

    @Test
    fun `битый sha1 - файл перекачивается`() {
        // локальный мини-HTTP-сервер раздаёт "новый" jar
        val server = com.sun.net.httpserver.HttpServer.create(java.net.InetSocketAddress(0), 0)
        val newContent = "newdata"
        server.createContext("/sodium.jar") { ex ->
            val bytes = newContent.toByteArray()
            ex.responseHeaders.add("Content-Length", bytes.size.toString())
            ex.sendResponseHeaders(200, bytes.size.toLong())
            ex.responseBody.use { it.write(bytes) }
        }
        server.start()
        try {
            val url = "http://127.0.0.1:${server.address.port}/sodium.jar"
            writeJar("sodium.jar", "oldcontent")
            // sha1 не совпал с pack.json → докачка
            var report = PackSync(modsDir, log = {}).sync(pack(fileJson("sodium.jar", sha1Of(newContent), url = url)))
            assertEquals(SyncAction.DOWNLOADED, report.entries.single().action)
            assertEquals(newContent, java.io.File(modsDir, "sodium.jar").readText())
            // совпал → KEPT, без скачивания
            report = PackSync(modsDir, log = {}).sync(pack(fileJson("sodium.jar", sha1Of(newContent), url = url)))
            assertEquals(SyncAction.KEPT, report.entries.single().action)
        } finally {
            server.stop(0)
        }
    }

    @Test
    fun `side=server не ставится локально`() {
        val report = PackSync(modsDir, log = {}).sync(
            pack(fileJson("servermod.jar", sha1Of("abc"), side = "server"))
        )
        // серверный мод не докачан и не удалён — просто пропущен
        assertFalse(java.io.File(modsDir, "servermod.jar").exists())
        assertTrue(report.entries.isEmpty())
    }

    @Test
    fun `лишний локальный jar удаляется`() {
        writeJar("sable.jar", "xyz")
        val report = PackSync(modsDir, log = {}).sync(pack(fileJson("sodium.jar", sha1Of("abc"))))
        // sodium не скачается с example (нет сервера) — FAILED, но sable удалён
        assertEquals(SyncAction.DELETED, report.entries.first { it.file.path == "sable.jar" }.action)
        assertFalse(java.io.File(modsDir, "sable.jar").exists())
    }

    @Test
    fun `недоступный url даёт FAILED а не краш`() {
        val report = PackSync(modsDir, log = {}).sync(
            pack(fileJson("sodium.jar", sha1Of("abc"), url = "http://127.0.0.1:1/no.jar"))
        )
        assertEquals(SyncAction.FAILED, report.entries.single().action)
        assertTrue(report.failed.single().detail.isNotEmpty())
    }

    @Test
    fun `путь с точкой-точка отклоняется`() {
        val report = PackSync(modsDir, log = {}).sync(
            pack(fileJson("../evil.jar", sha1Of("abc")))
        )
        assertEquals(SyncAction.FAILED, report.entries.single().action)
        assertTrue(report.entries.single().detail.contains("безопасн"))
    }

    private fun sha1Of(s: String) = Downloader.sha1(s.toByteArray())
}
