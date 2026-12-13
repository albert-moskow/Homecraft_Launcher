package ru.p7z.homecraft.core.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement

@Serializable
data class VersionManifest(
    val latest: LatestVersions = LatestVersions(),
    val versions: List<VersionEntry> = emptyList()
)

@Serializable
data class LatestVersions(
    val release: String = "",
    val snapshot: String = ""
)

@Serializable
data class VersionEntry(
    val id: String,
    val type: String = "release",
    val url: String,
    val time: String = "",
    val releaseTime: String = ""
)

@Serializable
data class VersionInfo(
    val id: String,
    val mainClass: String,
    val minecraftArguments: String? = null,
    val arguments: Arguments? = null,
    val assetIndex: AssetIndexRef,
    val assets: String = "legacy",
    val downloads: Downloads,
    val libraries: List<Library> = emptyList(),
    val logging: Logging? = null,
    val javaVersion: JavaVersion? = null
)

@Serializable
data class Arguments(
    val game: List<JsonElement> = emptyList(),
    val jvm: List<JsonElement> = emptyList()
)

@Serializable
data class AssetIndexRef(
    val id: String,
    val sha1: String,
    val size: Long,
    val totalSize: Long = 0,
    val url: String
)

@Serializable
data class Downloads(
    val client: Download? = null,
    val client_mappings: Download? = null,
    val server: Download? = null
)

@Serializable
data class Download(
    val sha1: String,
    val size: Long,
    val url: String
)

@Serializable
data class Library(
    val name: String,
    val downloads: LibraryDownloads? = null,
    val natives: Map<String, String>? = null,
    val rules: List<Rule>? = null,
    val url: String? = null
)

@Serializable
data class LibraryDownloads(
    val artifact: Artifact? = null,
    val classifiers: Map<String, Artifact>? = null
)

@Serializable
data class Artifact(
    val path: String,
    val sha1: String,
    val size: Long,
    val url: String
)

@Serializable
data class Rule(
    val action: String = "allow",
    val os: RuleOs? = null
)

@Serializable
data class RuleOs(
    val name: String? = null,
    val arch: String? = null,
    val version: String? = null
)

@Serializable
data class Logging(
    val client: LoggingFile? = null
)

@Serializable
data class LoggingFile(
    val file: LoggingFileRef? = null,
    val argument: String? = null,
    val type: String? = null
)

@Serializable
data class LoggingFileRef(
    val id: String,
    val sha1: String,
    val size: Long,
    val url: String
)

@Serializable
data class JavaVersion(
    val component: String? = null,
    val majorVersion: Int? = null
)
