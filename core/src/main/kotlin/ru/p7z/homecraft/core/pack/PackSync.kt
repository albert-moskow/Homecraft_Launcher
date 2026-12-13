package ru.p7z.homecraft.core.pack

import kotlinx.serialization.json.Json
import ru.p7z.homecraft.core.model.Pack
import ru.p7z.homecraft.core.model.PackFile
import ru.p7z.homecraft.core.model.SyncAction
import ru.p7z.homecraft.core.model.SyncEntry
import ru.p7z.homecraft.core.model.SyncReport
import ru.p7z.homecraft.core.net.Downloader
import ru.p7z.homecraft.core.net.ProgressListener
import java.io.File

/**
 * Синхронизация модов по pack.json ({files:[{path,url,sha1,size,side}], version}).
 * Сверяет sha1 локальных jar, докачивает только изменённые, удаляет лишние.
 */
object PackParser {
    val json = Json { ignoreUnknownKeys = true }

    fun parse(text: String): Pack = json.decodeFromString(text)
}

class PackSync(
    private val modsDir: File,
    private val progress: ProgressListener? = null,
    private val log: (String) -> Unit = {}
) {
    /**
     * Полная синхронизация каталога [modsDir] с [packText].
     * side="server" пропускается; side="both"/"client" ставятся локально.
     */
    fun sync(packText: String): SyncReport {
        val pack = PackParser.parse(packText)
        modsDir.mkdirs()
        val entries = mutableListOf<SyncEntry>()

        val wanted = pack.files.filter { it.side != "server" }.associateBy { it.path }
        val localFiles = modsDir.listFiles { f -> f.isFile && f.extension == "jar" }?.associateBy { it.name } ?: emptyMap()

        // 1. Нужные файлы: докачать отсутствующие/изменённые
        for ((path, pf) in wanted) {
            if (path.contains("..") || path.startsWith("/")) {
                entries += SyncEntry(pf, SyncAction.FAILED, "небезопасный путь $path")
                continue
            }
            val target = File(modsDir, path)
            if (localFiles.containsKey(path) && shaMatches(target, pf.sha1)) {
                entries += SyncEntry(pf, SyncAction.KEPT)
                continue
            }
            try {
                Downloader.download(pf.url, target, pf.sha1, progress)
                entries += SyncEntry(pf, SyncAction.DOWNLOADED)
            } catch (e: Exception) {
                entries += SyncEntry(pf, SyncAction.FAILED, e.message ?: e.javaClass.simpleName)
            }
        }

        // 2. Лишние локальные jar, которых нет в pack.json, — удалить
        for ((name, _) in localFiles) {
            if (!wanted.containsKey(name)) {
                val extra = PackFile(path = name, url = "", sha1 = "", side = "client")
                if (File(modsDir, name).delete()) {
                    entries += SyncEntry(extra, SyncAction.DELETED)
                } else {
                    entries += SyncEntry(extra, SyncAction.FAILED, "не удалось удалить")
                }
            }
        }
        log("pack.json v${pack.version}: скачано ${entries.count { it.action == SyncAction.DOWNLOADED }}, удалено ${entries.count { it.action == SyncAction.DELETED }}")
        return SyncReport(entries, pack.version)
    }

    private fun shaMatches(file: File, expected: String): Boolean = try {
        file.length() > 0 && Downloader.sha1(file) == expected
    } catch (e: Exception) {
        false
    }
}
