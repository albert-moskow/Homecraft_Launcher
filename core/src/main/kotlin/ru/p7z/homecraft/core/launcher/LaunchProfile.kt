package ru.p7z.homecraft.core.launcher

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import ru.p7z.homecraft.core.model.VersionInfo
import ru.p7z.homecraft.core.servers.ServerAddress
import java.io.File

/** Замена плейсхолдеров Mojang в аргументах игры. */
data class LaunchContext(
    val playerName: String,
    val playerUuid: String,
    val accessToken: String,      // для offline — "0"/пусто, сервер online-mode=false
    val gameDir: File,
    val assetsDir: File,
    val assetsIndexName: String,
    val versionName: String,
    val server: ServerAddress?
)

/**
 * Сборка профиля запуска: main class + полный classpath + аргументы из JSON версии.
 * Поддерживает ваниль и NeoForge (install_client.json от headless-инсталлера).
 */
object LaunchProfile {
    val json = Json { ignoreUnknownKeys = true }

    data class Profile(
        val mainClass: String,
        val jvmArgs: List<String>,
        val gameArgs: List<String>
    )

    fun build(
        versionJsonFile: File,
        memoryMb: Int,
        extraJvmArgs: List<String> = emptyList()
    ): Profile {
        val version = json.decodeFromString<VersionInfo>(versionJsonFile.readText())
        val libsRoot = versionJsonFile.parentFile // game/versions/<id>/ -> не всегда корень libs
        val gameRoot = gameRootOf(versionJsonFile)
        val classpath = mutableListClasspath(version, gameRoot) + versionJsonFile.parentFile
        val cp = classpath.joinToString(File.pathSeparator) { it.absolutePath }

        val jvm = mutableListOf(
            "-Xmx${memoryMb}M",
            "-Xms${memoryMb / 2}M",
            "-cp", cp
        )
        jvm += extraJvmArgs
        jvm += version.mainClass

        val args = mutableListOf<String>()
        version.arguments?.game?.forEach { el ->
            if (el is JsonPrimitive) args += el.content
        }
        // старый формат minecraftArguments
        version.minecraftArguments?.split(" ")?.let { legacy -> args.addAll(legacy) }

        return Profile(version.mainClass, jvm, args)
    }

    /** Подстановка плейсхолдеров в собранные game args. */
    fun substitute(args: List<String>, ctx: LaunchContext): List<String> = args.map { raw ->
        var a = raw
            .replace("\${auth_player_name}", ctx.playerName)
            .replace("\${version_name}", ctx.versionName)
            .replace("\${game_directory}", ctx.gameDir.absolutePath)
            .replace("\${assets_root}", ctx.assetsDir.absolutePath)
            .replace("\${assets_index_name}", ctx.assetsIndexName)
            .replace("\${auth_uuid}", ctx.playerUuid)
            .replace("\${auth_access_token}", ctx.accessToken)
            .replace("\${auth_session}", ctx.accessToken)
            .replace("\${user_type}", "msa")
            .replace("\${version_type}", "release")
            .replace("\${user_properties}", "{}")
            .replace("\${launcher_name}", "homecraft")
            .replace("\${launcher_version}", "0.1.0")
            .replace("\${clientid}", "homecraft")
        ctx.server?.let {
            a = a.replace("\${server_host}", it.host).replace("\${server_port}", it.port.toString())
        }
        a
    }

    private fun gameRootOf(versionJsonFile: File): File {
        // .../game/versions/<id>/<id>.json -> .../game
        return versionJsonFile.parentFile?.parentFile?.parentFile ?: versionJsonFile.parentFile ?: File(".")
    }

    private fun mutableListClasspath(version: VersionInfo, gameRoot: File): List<File> {
        val libs = version.libraries.mapNotNull { it.downloads?.artifact?.path }
        val libsDir = File(gameRoot, "libraries")
        return libs.map { File(libsDir, it) }.filter { it.exists() }
    }
}
