package ru.p7z.homecraft.core.net

import java.io.File
import java.io.IOException
import java.io.RandomAccessFile
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest

/** Прогресс скачивания: downloaded/total байт, total может быть -1. */
fun interface ProgressListener {
    fun onProgress(file: String, downloaded: Long, total: Long)
}

/**
 * Скачивание с докачкой после обрыва (Range) и проверкой sha1.
 * Никаких молчаливых ошибок: любое несоответствие хеша — ShaMismatch с понятным текстом.
 */
object Downloader {

    class ShaMismatch(val file: File, val expected: String, val actual: String) :
        IOException("Файл ${file.name}: контрольная сумма не совпала (ожидалось $expected, получено $actual)")

    fun sha1(file: File): String {
        val md = MessageDigest.getInstance("SHA-1")
        file.inputStream().use { input ->
            val buf = ByteArray(64 * 1024)
            while (true) {
                val n = input.read(buf)
                if (n < 0) break
                md.update(buf, 0, n)
            }
        }
        return md.digest().joinToString("") { "%02x".format(it) }
    }

    fun sha1(bytes: ByteArray): String =
        MessageDigest.getInstance("SHA-1").digest(bytes).joinToString("") { "%02x".format(it) }

    /**
     * Скачать [url] в [target] с докачкой и проверкой sha1 (если [sha1] не null).
     * Возвращает true, если файл скачан заново, false — если уже был на месте и валиден.
     */
    fun download(
        url: String,
        target: File,
        sha1: String? = null,
        progress: ProgressListener? = null
    ): Boolean {
        target.parentFile?.mkdirs()
        if (target.exists()) {
            val actual = sha1(target)
            if (sha1 == null || actual == sha1) return false
            // битый локальный файл — стираем и качаем заново
            target.delete()
        }
        var lastSha: String
        var attempts = 0
        while (true) {
            attempts++
            if (attempts > 5) throw IOException("Не удалось скачать $url после $attempts попыток")
            try {
                val resumed = target.exists()
                val conn = URL(url).openConnection() as HttpURLConnection
                conn.connectTimeout = 15_000
                conn.readTimeout = 30_000
                conn.instanceFollowRedirects = true
                if (resumed) conn.setRequestProperty("Range", "bytes=${target.length()}-")
                val code = conn.responseCode
                if (resumed && code == 200) {
                    // сервер не поддерживает докачку — начинаем с нуля
                    target.delete()
                } else if (code !in 200..299 && code != 206) {
                    throw IOException("HTTP $code при скачивании $url")
                }
                val total = conn.contentLengthLong.let { if (it > 0 && resumed) it + target.length() else it }
                conn.inputStream.use { input ->
                    RandomAccessFile(target, "rw").use { out ->
                        if (resumed && code == 206) out.seek(target.length())
                        val buf = ByteArray(64 * 1024)
                        var written = if (resumed && code == 206) target.length() else 0L
                        while (true) {
                            val n = input.read(buf)
                            if (n < 0) break
                            out.write(buf, 0, n)
                            written += n
                            progress?.onProgress(target.name, written, total)
                        }
                    }
                }
                lastSha = sha1(target)
                if (sha1 != null && lastSha != sha1) throw ShaMismatch(target, sha1, lastSha)
                return true
            } catch (e: ShaMismatch) {
                target.delete()
                throw e // хеш от сервера не сходится — это не обрыв, повторять бессмысленно
            } catch (e: IOException) {
                target.delete()
                if (attempts >= 5) throw IOException("Обрыв при скачивании $url: ${e.message}", e)
                // обрыв — цикл повторит попытку с нуля
            }
        }
    }
}
