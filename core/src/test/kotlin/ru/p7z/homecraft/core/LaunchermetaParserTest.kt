package ru.p7z.homecraft.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import ru.p7z.homecraft.core.downloader.LaunchermetaParser
import ru.p7z.homecraft.core.model.VersionEntry

class LaunchermetaParserTest {

    @Test
    fun `парсинг манифеста версий`() {
        val manifestJson = """
        {
          "latest": {"release": "1.21.1", "snapshot": "24w33a"},
          "versions": [
            {"id": "1.21.1", "type": "release", "url": "https://piston-meta.mojang.com/v1/packages/aa/11/1.21.1.json", "time": "2024-08-08T13:24:23+00:00", "releaseTime": "2024-08-08T13:19:53+00:00"},
            {"id": "1.20.4", "type": "old_beta", "url": "https://piston-meta.mojang.com/v1/packages/bb/22/1.20.4.json", "time": "t", "releaseTime": "t"}
          ]
        }
        """.trimIndent()
        val manifest = LaunchermetaParser.parseManifest(manifestJson)
        assertEquals("1.21.1", manifest.latest.release)
        assertEquals(2, manifest.versions.size)
        val entry = LaunchermetaParser.findVersion(manifest, "1.21.1")
        assertTrue(entry.url.contains("1.21.1.json"))
        assertEquals(VersionEntry::class.java, entry.javaClass)
    }

    @Test(expected = IllegalArgumentException::class)
    fun `версия не найдена - понятная ошибка`() {
        LaunchermetaParser.findVersion(LaunchermetaParser.parseManifest("""{"latest":{"release":"x"},"versions":[]}"""), "9.9.9")
    }

    @Test
    fun `парсинг версии с клиентом и библиотеками`() {
        val versionJson = """
        {
          "id": "1.21.1", "mainClass": "net.minecraft.client.main.Main",
          "assetIndex": {"id": "17", "sha1": "aaaa", "size": 400000, "totalSize": 600000000, "url": "https://piston-meta.mojang.com/v1/packages/aa/22/17.json"},
          "downloads": {"client": {"sha1": "cc01", "size": 25800000, "url": "https://piston-data.mojang.com/v1/objects/cc01/client.jar"}},
          "libraries": [
            {"name": "com.mojang:brigadier:1.0.18", "downloads": {"artifact": {"path": "com/mojang/brigadier/1.0.18/brigadier-1.0.18.jar", "sha1": "s1", "size": 1, "url": "https://libraries.minecraft.net/com/mojang/brigadier/1.0.18/brigadier-1.0.18.jar"}}},
            {"name": "org.lwjgl:lwjgl:3.3.1", "rules": [{"action": "allow", "os": {"name": "linux"}}], "downloads": {"artifact": {"path": "org/lwjgl/lwjgl/3.3.1/lwjgl-3.3.1.jar", "sha1": "s2", "size": 2, "url": "https://libraries.minecraft.net/lwjgl.jar"}}},
            {"name": "ca.weblite:java-objc-bridge:1.0.0", "rules": [{"action": "allow", "os": {"name": "osx"}}], "downloads": {"artifact": {"path": "ca/weblite/x.jar", "sha1": "s3", "size": 3, "url": "https://x/y.jar"}}},
            {"name": "net.java.dev.jna:jna:5.13.0", "rules": [{"action": "allow", "os": {"name": "linux", "arch": "x86_64"}}]}
          ]
        }
        """.trimIndent()
        val version = LaunchermetaParser.parseVersion(versionJson)
        assertEquals("net.minecraft.client.main.Main", version.mainClass)
        val cp = LaunchermetaParser.classpathLibraries(version)
        // osx-библиотека отфильтрована, арч-зависимая (x86_64) тоже не пройдёт без совпадения арч
        assertTrue(cp.any { it.name.startsWith("com.mojang:brigadier") })
        assertTrue(cp.none { it.name.startsWith("ca.weblite") })
    }
}
