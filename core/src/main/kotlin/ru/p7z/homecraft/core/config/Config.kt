package ru.p7z.homecraft.core.config

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import ru.p7z.homecraft.core.servers.ServerAddress
import java.io.File

enum class Renderer { GL4ES, ZINK, ANGLE }
enum class AccountMode { OFFLINE, MSA }

@Serializable
data class Config(
    val addresses: List<ServerAddress> = emptyList(),
    val selectedAddressIndex: Int = 0,
    val memoryMb: Int = 2048,               // 2048..4096
    val renderer: String = "GL4ES",
    val accountMode: String = "OFFLINE",
    val nickname: String = "Player",
    val packUrl: String = "https://raw.githubusercontent.com/albert-moskow/Homecraft/main/pack.json",
    val minecraftVersion: String = "1.21.1",
    val neoforgeVersion: String = "21.1.268",
    val jreDownloadUrl: String? = null       // докачка Java-ядра при первом запуске (план Б ТЗ)
) {
    val selectedAddress: ServerAddress?
        get() = addresses.getOrNull(selectedAddressIndex)

    val rendererEnum: Renderer
        get() = runCatching { Renderer.valueOf(renderer) }.getOrDefault(Renderer.GL4ES)

    val accountModeEnum: AccountMode
        get() = runCatching { AccountMode.valueOf(accountMode) }.getOrDefault(AccountMode.OFFLINE)
}

/**
 * Конфиг лаунчера. Значения по умолчанию грузятся из assets/default-config.json
 * при первом запуске — адреса НЕ вшиты в код, их можно менять без пересборки APK.
 */
class ConfigStore(private val file: File, defaultJson: String? = null) {
    val json = Json { ignoreUnknownKeys = true; prettyPrint = true }
    private val log = java.util.logging.Logger.getLogger("ConfigStore")

    var config: Config = load(defaultJson)
        private set

    private fun load(defaultJson: String?): Config {
        if (file.exists() && file.length() > 0) {
            val parsed = runCatching { json.decodeFromString<Config>(file.readText()) }
            if (parsed.isSuccess) return parsed.getOrThrow()
            // битый конфиг — откат к встроенным дефолтам, а не пустая конфигурация
            log.warning("Конфиг ${file.name} повреждён, использую значения по умолчанию")
        }
        val initial = defaultJson?.let {
            runCatching { json.decodeFromString<Config>(it) }.getOrNull()
        } ?: Config()
        save(initial)
        return initial
    }

    fun save(value: Config = config) {
        file.parentFile?.mkdirs()
        file.writeText(json.encodeToString(Config.serializer(), value))
        config = value
    }

    fun update(transform: (Config) -> Config) = save(transform(config))
}
