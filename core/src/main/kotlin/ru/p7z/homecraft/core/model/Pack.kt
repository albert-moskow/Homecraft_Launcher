package ru.p7z.homecraft.core.model

import kotlinx.serialization.Serializable

/** Файл из pack.json: {files:[{path,url,sha1,size,side}], version}. side: "client"|"server"|"both". */
@Serializable
data class PackFile(
    val path: String,
    val url: String,
    val sha1: String,
    val size: Long = 0,
    val side: String = "both"
)

@Serializable
data class Pack(
    val files: List<PackFile> = emptyList(),
    val version: String = ""
)

/** Результат сверки одного файла при синхронизации. */
enum class SyncAction { DOWNLOADED, KEPT, DELETED, FAILED }

data class SyncEntry(val file: PackFile, val action: SyncAction, val detail: String = "")

data class SyncReport(val entries: List<SyncEntry>, val packVersion: String) {
    val failed: List<SyncEntry> get() = entries.filter { it.action == SyncAction.FAILED }
    val downloaded: Int get() = entries.count { it.action == SyncAction.DOWNLOADED }
    val deleted: Int get() = entries.count { it.action == SyncAction.DELETED }
}
