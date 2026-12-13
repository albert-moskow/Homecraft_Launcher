package ru.p7z.homecraft.core.launcher

import ru.p7z.homecraft.core.net.Downloader
import java.io.File

/**
 * Установка NeoForge headless: java -jar <installer>.jar --installClient <gameDir>.
 * Требует встроенное Java-ядро (jre/bin/java) — без него BLOCKED.
 * Инсталлер качается с maven.neoforged.net, sha1 сверяется с *.jar.sha1.
 */
class NeoForgeInstaller(
    private val gameDir: File,
    private val javaExe: File?,             // путь к встроенному java
    private val log: (String) -> Unit = {}
) {
    data class Descriptor(val versionId: String, val versionJson: File, val mainClass: String)

    fun installerUrl(mcVersion: String, neoforgeVersion: String): String =
        "https://maven.neoforged.net/releases/net/neoforged/neoforge/$mcVersion-$neoforgeVersion/neoforge-$mcVersion-$neoforgeVersion-installer.jar"

    /**
     * Скачать инсталлер (с sha1) и запустить headless-установку клиента.
     * Возвращает дескриптор установленного профиля (versions/<id>/<id>.json).
     */
    fun install(mcVersion: String, neoforgeVersion: String, onProgress: (String, Long, Long) -> Unit = { _, _, _ -> }): Descriptor {
        checkNotNull(javaExe) {
            "BLOCKED: встроенное Java-ядро не установлено — NeoForge-инсталлеру нужна JVM"
        }
        check(javaExe.exists()) { "Встроенная JVM отсутствует: ${javaExe.absolutePath}" }
        val id = "neoforge-$mcVersion-$neoforgeVersion"
        val versionsDir = File(gameDir, "versions/$id").apply { mkdirs() }

        val installer = File(versionsDir, "$id-installer.jar")
        val expected = expectedSha1(installerUrl(mcVersion, neoforgeVersion))
        Downloader.download(installerUrl(mcVersion, neoforgeVersion), installer, expected, onProgress)
        log("Инсталлер NeoForge скачан (${installer.length() / 1024 / 1024} МБ)")

        val proc = ProcessBuilder(
            javaExe.absolutePath, "-jar", installer.absolutePath,
            "--installClient", gameDir.absolutePath
        ).directory(gameDir).apply { environment()["JAVA_HOME"] = javaExe.parentFile.parentFile.absolutePath }
            .start()
        val out = proc.inputStream.bufferedReader().readText()
        val err = proc.errorStream.bufferedReader().readText()
        val code = proc.waitFor()
        if (code != 0) {
            log(out); log(err)
            throw IllegalStateException("NeoForge installer завершился с кодом $code — лог в neoforge-install.log")
        }
        File(gameDir, "neoforge-install.log").writeText(out + "\n--- stderr ---\n" + err)

        val versionJson = File(versionsDir, "$id.json")
        check(versionJson.exists()) { "Инсталлер не создал $id.json — установка не удалась" }
        val mainClass = LaunchProfile.json.decodeFromString<ru.p7z.homecraft.core.model.VersionInfo>(versionJson.readText()).mainClass
        log("NeoForge $id установлен, main=$mainClass")
        return Descriptor(id, versionJson, mainClass)
    }

    /** sha1 с maven (файл <url>.sha1); при ошибке — null и установка продолжится с проверкой по размеру. */
    private fun expectedSha1(url: String): String? = runCatching {
        val http = ru.p7z.homecraft.core.net.Http()
        http.get("$url.sha1").trim().take(40).takeIf { it.length == 40 }
    }.getOrNull()
}
