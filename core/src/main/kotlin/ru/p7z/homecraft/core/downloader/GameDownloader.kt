package ru.p7z.homecraft.core.downloader

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import ru.p7z.homecraft.core.model.VersionInfo
import ru.p7z.homecraft.core.net.Downloader
import ru.p7z.homecraft.core.net.Http
import ru.p7z.homecraft.core.net.ProgressListener
import java.io.File

/**
 * Загрузка окружения Minecraft: клиент jar, библиотеки, индекс и объекты assets.
 * Файловая схема: <root>/game/{versions,libraries}, <root>/assets.
 * Каждое скачивание — с sha1-проверкой и докачкой после обрыва.
 */
class GameDownloader(
    private val root: File,
    private val http: Http = Http(),
    private val progress: ProgressListener? = null,
    private val log: (String) -> Unit = {}
) {
    data class Result(val versionJson: VersionInfo, val clientJar: File, val classpath: List<File>)

    fun downloadVersion(versionId: String): Result {
        val versionsDir = File(root, "game/versions/$versionId").apply { mkdirs() }
        val manifest = LaunchermetaParser.parseManifest(http.get(LaunchermetaParser.MANIFEST_URL))
        val entry = LaunchermetaParser.findVersion(manifest, versionId)
        log("Манифест: версия $versionId найдена")

        val versionUrl = entry.url
        val versionJsonFile = File(versionsDir, "$versionId.json")
        val versionJsonText = if (versionJsonFile.exists()) versionJsonFile.readText() else http.get(versionUrl)
        LaunchermetaParser.parseVersion(versionJsonText) // валидация перед сохранением
        versionJsonFile.writeText(versionJsonText)
        val version = LaunchermetaParser.parseVersion(versionJsonText)

        // 1. Клиент jar
        val client = LaunchermetaParser.clientDownload(version)
        val clientJar = File(versionsDir, "$versionId.jar")
        if (Downloader.download(client.url, clientJar, client.sha1, progress)) {
            log("Клиент 1.21.1 скачан (${clientJar.length() / 1024 / 1024} МБ)")
        } else log("Клиент уже на месте, sha1 совпал")

        // 2. Библиотеки (linux-совместимые, артефакты без natives)
        val libsDir = File(root, "game/libraries")
        val classpath = mutableListOf(clientJar)
        for (lib in LaunchermetaParser.classpathLibraries(version)) {
            val art = lib.downloads?.artifact ?: continue
            val target = File(libsDir, art.path)
            try {
                Downloader.download(art.url, target, art.sha1, progress)
            } catch (e: Exception) {
                log("Библиотека ${lib.name}: ${e.message}")
                throw e
            }
            classpath += target
        }
        log("Библиотек: ${classpath.size}")

        // 3. Assets
        downloadAssets(version)

        return Result(version, clientJar, classpath)
    }

    private fun downloadAssets(version: VersionInfo) {
        val index = version.assetIndex
        val indexFile = File(root, "assets/indexes/${index.id}.json")
        val indexText = if (indexFile.exists()) indexFile.readText() else http.get(index.url)
        indexFile.parentFile.mkdirs()
        indexFile.writeText(indexText)

        val objects = Json.parseToJsonElement(indexText).jsonObject["objects"] as? JsonObject ?: return
        val objectsDir = File(root, "assets/objects")
        var done = 0
        for ((_, value) in objects) {
            val obj = value.jsonObject
            val hash = obj["hash"]!!.toString().trim('"')
            val prefix = hash.substring(0, 2)
            val target = File(objectsDir, "$prefix/$hash")
            if (!target.exists() || Downloader.sha1(target) != hash) {
                Downloader.download("https://resources.download.minecraft.net/$prefix/$hash", target, hash)
            }
            done++
            if (done % 200 == 0) progress?.onProgress("assets", done.toLong(), objects.size.toLong())
        }
        log("Assets: $done объектов")
    }

    /** Аргументы JVM для запуска ванили (класс GameDownloader знает структуру версии). */
    fun vanillaJvmArgs(version: VersionInfo, classpath: List<File>, memoryMb: Int): List<String> = buildList {
        add("-Xmx${memoryMb}M")
        add("-Xms${memoryMb / 2}M")
        add("-cp")
        add(classpath.joinToString(File.pathSeparator) { it.absolutePath })
        // assets-индекс обязателен для входа в меню
        add("-Dminecraft.launcher.brand=homecraft")
        add("-Dminecraft.launcher.version=0.1.0")
    }
}
