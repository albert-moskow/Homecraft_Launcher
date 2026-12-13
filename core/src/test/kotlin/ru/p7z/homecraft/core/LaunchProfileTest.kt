package ru.p7z.homecraft.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import ru.p7z.homecraft.core.launcher.LaunchContext
import ru.p7z.homecraft.core.launcher.LaunchProfile
import ru.p7z.homecraft.core.servers.ServerAddress
import java.io.File

class LaunchProfileTest {
    @get:Rule
    val tmp = TemporaryFolder()

    // ${D} в raw-строке даёт "${...}" — плейсхолдеры Mojang
    private val D = "${'$'}"
    private val versionJson = """
    {
      "id": "1.21.1", "mainClass": "net.minecraft.client.main.Main",
      "assetIndex": {"id": "17", "sha1": "a", "size": 1, "url": "u"},
      "downloads": {"client": {"sha1": "c", "size": 1, "url": "u"}},
      "arguments": {"game": ["--username", "${D}{auth_player_name}", "--version", "${D}{version_name}", "--gameDir", "${D}{game_directory}", "--assetsDir", "${D}{assets_root}", "--assetIndex", "${D}{assets_index_name}", "--uuid", "${D}{auth_uuid}", "--accessToken", "${D}{auth_access_token}", "--userType", "${D}{user_type}", "--server", "${D}{server_host}", "--port", "${D}{server_port}"]}
    }
    """.trimIndent()

    @Test
    fun `сборка профиля - main class и jvm args`() {
        val dir = tmp.newFolder()
        val versionsDir = File(dir, "game/versions/1.21.1").apply { mkdirs() }
        val jsonFile = File(versionsDir, "1.21.1.json").apply { writeText(versionJson) }
        val profile = LaunchProfile.build(jsonFile, memoryMb = 2048)
        assertEquals("net.minecraft.client.main.Main", profile.mainClass)
        assertTrue(profile.jvmArgs.contains("-Xmx2048M"))
        assertTrue(profile.jvmArgs.contains("-cp"))
    }

    @Test
    fun `подстановка плейсхолдеров и адреса сервера`() {
        val ctx = LaunchContext(
            playerName = "Steve", playerUuid = "uuid-1", accessToken = "0",
            gameDir = File("/data/game"), assetsDir = File("/data/assets"), assetsIndexName = "17",
            versionName = "1.21.1", server = ServerAddress("homecraft.p7z.ru", 25565)
        )
        val args = LaunchProfile.substitute(
            listOf("--username", "\${auth_player_name}", "--server", "\${server_host}", "--port", "\${server_port}"),
            ctx
        )
        assertEquals(listOf("--username", "Steve", "--server", "homecraft.p7z.ru", "--port", "25565"), args)
    }
}
