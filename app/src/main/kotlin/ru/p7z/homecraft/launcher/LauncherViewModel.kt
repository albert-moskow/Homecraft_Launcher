package ru.p7z.homecraft.launcher

import android.app.Application
import androidx.compose.runtime.mutableStateOf
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import ru.p7z.homecraft.core.config.AccountMode
import ru.p7z.homecraft.core.config.ConfigStore
import ru.p7z.homecraft.core.downloader.GameDownloader
import ru.p7z.homecraft.core.launcher.LaunchContext
import ru.p7z.homecraft.core.launcher.LaunchProfile
import ru.p7z.homecraft.core.launcher.NeoForgeInstaller
import ru.p7z.homecraft.core.net.Downloader
import ru.p7z.homecraft.core.net.Http
import ru.p7z.homecraft.core.net.ProgressListener
import ru.p7z.homecraft.core.pack.PackSync
import ru.p7z.homecraft.core.ping.ServerStatus
import ru.p7z.homecraft.core.servers.AddressSelector
import ru.p7z.homecraft.core.servers.ServerAddress
import java.io.File
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.SocketTimeoutException

enum class Screen { MAIN, SETTINGS, LOGS, HELP, ABOUT }
enum class PrepState { IDLE, RUNNING, DONE, ERROR }

/**
 * Главный движок UI: подготовка окружения (этапы 1–5), статус сервера, запуск игры (этап 4).
 * Состояние — Compose-observable, экраны перерисовываются сами.
 */
class LauncherViewModel(app: Application) : AndroidViewModel(app) {

    val root: File = app.getExternalFilesDir(null) ?: app.filesDir
    val store: ConfigStore

    init {
        val defaults = runCatching {
            app.assets.open("default-config.json").bufferedReader().readText()
        }.getOrNull()
        store = ConfigStore(File(root, "launcher-config.json"), defaults)
        LauncherLog.init(app)
        LauncherLog.log("Homecraft Launcher запущен, данные: ${root.absolutePath}")
    }

    val screen = mutableStateOf(Screen.MAIN)
    val prepState = mutableStateOf(PrepState.IDLE)
    val prepMessage = mutableStateOf("")
    val prepProgress = mutableStateOf(-1f)          // 0..1, -1 = неопределённо
    val status = mutableStateOf<ServerStatus?>(null)
    val statusError = mutableStateOf<String?>(null)
    val voiceWarning = mutableStateOf<String?>(null)
    val gameRunning = mutableStateOf(false)
    val gameExitMessage = mutableStateOf<String?>(null)
    val logTick = mutableStateOf(0)                  // счётчик строк для экрана логов

    fun config() = store.config
    fun updateConfig(transform: (ru.p7z.homecraft.core.config.Config) -> ru.p7z.homecraft.core.config.Config) {
        store.update(transform)
        logTick.value++ // триггер перерисовки после изменения конфига
    }

    /** Этап 5: статус сервера MC ping-протоколом к выбранному адресу. */
    fun refreshStatus() {
        viewModelScope.launch(Dispatchers.IO) {
            val addr = store.config.selectedAddress ?: return@launch
            val (target, result) = AddressSelector.statusOf(addr)
            result.fold(
                onSuccess = { st ->
                    status.value = st
                    statusError.value = null
                    LauncherLog.log("Сервер ${target.host}:${target.port} онлайн — ${st.versionName}, игроков ${st.playersOnline}/${st.playersMax}")
                },
                onFailure = {
                    status.value = null
                    val alt = AddressSelector.pick(store.config.addresses.filter { a -> a != target }).first
                    statusError.value = "${target.host}:${target.port} недоступен" +
                            (alt?.let { " — доступен альтернативный ${it.host}:${it.port}" } ?: " — ни один адрес не отвечает")
                    LauncherLog.log("ПРЕДУПРЕЖДЕНИЕ: ${statusError.value}")
                }
            )
            checkVoiceChat(addr)
            logTick.value++
        }
    }

    /**
     * Голос (Simple Voice Chat, UDP 24454). Сервер не обязан отвечать на произвольный
     * UDP-пакет, поэтому таймаут — не признак проблемы: предупреждаем только
     * при явной недоступности сети или для туннельного адреса (UDP там может не проходить).
     * В любом случае игру не роняем.
     */
    private fun checkVoiceChat(addr: ServerAddress) {
        val isTunnel = addr.label.contains("туннел", ignoreCase = true) ||
                addr.note.contains("туннел", ignoreCase = true)
        val probe = try {
            DatagramSocket().use { s ->
                s.soTimeout = 1000
                s.send(DatagramPacket(byteArrayOf(0), 1, InetAddress.getByName(addr.host), 24454))
                s.receive(DatagramPacket(ByteArray(64), 64))
                "answered"   // ответ получен — UDP точно проходит
            }
        } catch (e: SocketTimeoutException) {
            "timeout"        // нет ответа — серому пакету отвечать не обязаны
        } catch (e: Exception) {
            "unreachable"    // сеть/порт явно недоступны
        }
        voiceWarning.value = when {
            probe == "answered" -> null
            probe == "unreachable" ->
                "Голосовой чат: UDP 24454 недоступен через ${addr.host} — голос не будет работать, игра продолжит работу."
            isTunnel ->
                "Голосовой чат: через playit-туннель UDP может не проходить — голос может не работать. " +
                        "Если нужен голос, переключитесь на прямой адрес в настройках."
            else -> null
        }.also { if (it != null) LauncherLog.log("ПРЕДУПРЕЖДЕНИЕ: $it") }
    }

    /** Выбор адреса: первый доступный из списка, с сохранением в конфиг (Этап 5). */
    fun autoSelectAddress() {
        val picked = AddressSelector.pick(store.config.addresses).first ?: return
        val idx = store.config.addresses.indexOf(picked)
        if (idx != store.config.selectedAddressIndex) {
            store.update { it.copy(selectedAddressIndex = idx) }
            LauncherLog.log("Выбран адрес ${picked.host}:${picked.port}")
        }
    }

    /** Этапы 1–4: JRE, клиент 1.21.1 (sha1 + докачка), NeoForge, pack.json. */
    fun prepareEnvironment() {
        if (prepState.value == PrepState.RUNNING) return
        prepState.value = PrepState.RUNNING
        prepProgress.value = -1f
        val progress = ProgressListener { name, done, total ->
            prepProgress.value = if (total > 0) done.toFloat() / total else -1f
            prepMessage.value = "Скачивание: $name"
        }
        viewModelScope.launch(Dispatchers.IO) {
            try {
                prepMessage.value = "Проверка Java-ядра"
                if (!GameRuntime.jvmPresent(root)) {
                    val jreUrl = store.config.jreDownloadUrl
                        ?: throw IllegalStateException(
                            "BLOCKED: встроенное Java-ядро не найдено (files/jre). " +
                            "Соберите его скриптом native/openjdk/build.sh и положите в jre/ " +
                            "или укажите jreDownloadUrl в конфиге."
                        )
                    prepMessage.value = "Докачка Java-ядра"
                    Downloader.download(jreUrl, File(root, "jre.tar.gz"), null, progress)
                    LauncherLog.log("Java-ядро докачано, распаковка")
                    unpackTarGz(File(root, "jre.tar.gz"), root)
                }

                prepMessage.value = "Скачивание Minecraft ${store.config.minecraftVersion}"
                val gd = GameDownloader(File(root, "game"), progress = progress, log = { LauncherLog.log(it) })
                gd.downloadVersion(store.config.minecraftVersion)

                prepMessage.value = "Установка NeoForge ${store.config.neoforgeVersion}"
                val installer = NeoForgeInstaller(root, findJavaExe(), log = { LauncherLog.log(it) })
                val neoforge = installer.install(store.config.minecraftVersion, store.config.neoforgeVersion)

                prepMessage.value = "Синхронизация модов (pack.json)"
                runCatching { Http().get(store.config.packUrl) }
                    .onSuccess { packText ->
                        val report = PackSync(File(root, "mods"), progress, log = { LauncherLog.log(it) }).sync(packText)
                        if (report.failed.isNotEmpty()) {
                            LauncherLog.log("ПРЕДУПРЕЖДЕНИЕ: ${report.failed.size} модов не синхронизировано, список в логах")
                        }
                    }
                    .onFailure { LauncherLog.error("pack.json недоступен, моды пропущены", it) }

                prepState.value = PrepState.DONE
                prepMessage.value = "Готово: ${neoforge.versionId}"
            } catch (e: Exception) {
                prepState.value = PrepState.ERROR
                prepMessage.value = e.message ?: e.javaClass.simpleName
                LauncherLog.error("Подготовка окружения не удалась", e)
            } finally {
                logTick.value++
            }
        }
    }

    /** Этап 4: запуск NeoForge-профиля, адрес сервера — из конфига, не из кода. */
    fun launchGame() {
        val rt = GameRuntime.state()
        if (rt is GameRuntime.RuntimeState.NativeMissing) {
            gameExitMessage.value = "BLOCKED: homecraft-rt.so не собран (этап 2, native/). " +
                    "Игра не стартует — это честная блокировка, а не заглушка."
            LauncherLog.error(gameExitMessage.value ?: "")
            return
        }
        val neoId = "neoforge-${store.config.minecraftVersion}-${store.config.neoforgeVersion}"
        val versionJson = File(root, "game/versions/$neoId/$neoId.json")
        if (!versionJson.exists()) {
            prepareEnvironment() // окружения нет — готовим, повторный тап запустит
            return
        }
        val cfg = store.config
        val profile = LaunchProfile.build(versionJson, memoryMb = cfg.memoryMb.coerceIn(2048, 4096))
        val ctx = LaunchContext(
            playerName = cfg.nickname,
            playerUuid = offlineUuid(cfg.nickname),
            accessToken = if (cfg.accountModeEnum == AccountMode.MSA) "msa-token" else "0",
            gameDir = root,
            assetsDir = File(root, "assets"),
            assetsIndexName = "17",
            versionName = neoId,
            server = cfg.selectedAddress
        )
        val args = LaunchProfile.substitute(profile.gameArgs, ctx).toTypedArray()
        gameRunning.value = true
        viewModelScope.launch(Dispatchers.IO) {
            try {
                val addr = cfg.selectedAddress
                LauncherLog.log("Запуск ${profile.mainClass} → ${addr?.host}:${addr?.port}")
                val code = GameRuntime.startGame(
                    javaHome = File(root, "jre").absolutePath,
                    classpath = profile.jvmArgs[profile.jvmArgs.indexOf("-cp") + 1],
                    mainClass = profile.mainClass,
                    args = args,
                    gameDir = root.absolutePath
                )
                gameExitMessage.value = "Игра завершилась с кодом $code"
            } catch (e: Exception) {
                gameExitMessage.value = "Краш рантайма: ${e.message}"
                LauncherLog.error("Краш рантайма", e)
            } finally {
                gameRunning.value = false
                logTick.value++
            }
        }
    }

    private fun findJavaExe(): File? =
        listOf(File(root, "jre/bin/java"), File(root, "jre/bin/java-arm64")).firstOrNull { it.exists() }

    /** offline-ник → UUID v3 по имени (как в оффлайн-режиме серверов). */
    private fun offlineUuid(name: String): String =
        java.util.UUID.nameUUIDFromBytes("OfflinePlayer:$name".toByteArray()).toString()

    private fun unpackTarGz(archive: File, to: File) {
        val code = ProcessBuilder("tar", "-xzf", archive.absolutePath, "-C", to.absolutePath)
            .start().waitFor()
        if (code != 0) throw IllegalStateException("Распаковка JRE не удалась (код $code)")
        archive.delete()
    }
}
