package ru.p7z.homecraft.launcher

import android.content.Context
import java.io.File
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter

/**
 * Логи лаунчера: файл + кольцевой буфер для экрана «Логи».
 * Никаких молчаливых крашей: каждая ошибка сети/диска/памяти попадает сюда.
 */
object LauncherLog {
    private const val MAX_LINES = 2000
    private val buffer = ArrayDeque<String>(MAX_LINES)
    private var logFile: File? = null
    private val fmt = DateTimeFormatter.ofPattern("HH:mm:ss")

    val lines: List<String> get() = synchronized(buffer) { buffer.toList() }

    fun init(context: Context) {
        val dir = File(context.getExternalFilesDir(null) ?: context.filesDir, "logs")
        dir.mkdirs()
        logFile = File(dir, "launcher.log")
        synchronized(buffer) {
            if (buffer.isEmpty()) log("Homecraft Launcher 0.1.0 запущен")
        }
    }

    fun log(message: String) {
        val line = "[${LocalDateTime.now().format(fmt)}] $message"
        synchronized(buffer) {
            buffer.addLast(line)
            while (buffer.size > MAX_LINES) buffer.removeFirst()
        }
        logFile?.let { it.appendText(line + "\n") }
        android.util.Log.i("Homecraft", message)
    }

    fun error(message: String, t: Throwable? = null) {
        log("ОШИБКА: $message${t?.let { ": ${it.message ?: it.javaClass.simpleName}" } ?: ""}")
    }
}
