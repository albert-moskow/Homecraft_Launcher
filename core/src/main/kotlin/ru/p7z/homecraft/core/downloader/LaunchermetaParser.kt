package ru.p7z.homecraft.core.downloader

import kotlinx.serialization.json.Json
import ru.p7z.homecraft.core.model.Download
import ru.p7z.homecraft.core.model.Library
import ru.p7z.homecraft.core.model.VersionEntry
import ru.p7z.homecraft.core.model.VersionInfo
import ru.p7z.homecraft.core.model.VersionManifest
import ru.p7z.homecraft.core.net.Http
import java.io.File

/** Парсер launchermeta Mojang (version_manifest_v2.json + JSON версии). */
object LaunchermetaParser {
    val json = Json { ignoreUnknownKeys = true }

    const val MANIFEST_URL = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"

    fun parseManifest(text: String): VersionManifest = json.decodeFromString(text)

    fun parseVersion(text: String): VersionInfo = json.decodeFromString(text)

    /** Найти запись версии в манифесте по id (например "1.21.1"). */
    fun findVersion(manifest: VersionManifest, id: String): VersionEntry =
        manifest.versions.firstOrNull { it.id == id }
            ?: throw IllegalArgumentException("Версия $id не найдена в launchermeta Mojang")

    /**
     * Библиотеки, нужные на нашей платформе (linux arm64).
     * Правила Mojang: ось "linux" разрешена, "osx"/"windows" — нет.
     * Нативные классификаторы Mojang для Android непригодны — их заменяют
     * наши порты (gl4es/LWJGL/OpenAL/SDL2), см. native/.
     */
    fun allowedOnLinuxArm64(lib: Library): Boolean {
        val rules = lib.rules ?: return true
        var allowed = false
        for (rule in rules) {
            val osName = rule.os?.name
            if (osName != null && osName != "linux") {
                if (rule.action == "allow") return false
                if (rule.action == "disallow") allowed = true // запрещена на других осях — значит разрешена здесь
                continue
            }
            when (rule.action) {
                "allow" -> allowed = true
                "disallow" -> return false
            }
        }
        return allowed
    }

    fun classpathLibraries(version: VersionInfo): List<Library> =
        version.libraries.filter { allowedOnLinuxArm64(it) && it.downloads?.artifact != null }

    fun clientDownload(version: VersionInfo): Download =
        version.downloads.client
            ?: throw IllegalArgumentException("В версии ${version.id} нет ссылки на клиент jar")
}
