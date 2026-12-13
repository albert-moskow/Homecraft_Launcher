package ru.p7z.homecraft.core

import org.junit.Assume.assumeTrue
import org.junit.Test
import ru.p7z.homecraft.core.downloader.LaunchermetaParser
import ru.p7z.homecraft.core.net.Http
import ru.p7z.homecraft.core.ping.ServerPing

/**
 * Живая проверка ядра: launchermeta Mojang + MC ping к реальным адресам сервера.
 * Опциональная: запускается только с HOMECRAFT_LIVE=1 (в CI не завязан на доступность сервера).
 */
class LiveCheckTest {
    @Test
    fun `launchermeta и ping реальных серверов`() {
        assumeTrue("Живая проверка: запустите с HOMECRAFT_LIVE=1",
            System.getenv("HOMECRAFT_LIVE") == "1")
        val http = Http()
        val manifest = LaunchermetaParser.parseManifest(http.get(LaunchermetaParser.MANIFEST_URL))
        val entry = LaunchermetaParser.findVersion(manifest, "1.21.1")
        println("launchermeta: 1.21.1 -> ${entry.url.take(60)}...")
        val version = LaunchermetaParser.parseVersion(http.get(entry.url))
        println("mainClass: ${version.mainClass}, клиент: ${version.downloads.client!!.size / 1024 / 1024} МБ, библиотек: ${version.libraries.size}")
        println("classpath-библиотек (linux): ${LaunchermetaParser.classpathLibraries(version).size}")
        for (a in listOf("homecraft.p7z.ru" to 25565, "vivo-figurine.tun.ply.gg" to 34050)) {
            try {
                val st = ServerPing().ping(a.first, a.second)
                println("PING ${a.first}:${a.second} -> ${st.versionName}, игроки ${st.playersOnline}/${st.playersMax}, MOTD: ${st.motd.take(50)}")
            } catch (e: Exception) {
                println("PING ${a.first}:${a.second} -> недоступен: ${e.message?.take(80)}")
            }
        }
    }
}
