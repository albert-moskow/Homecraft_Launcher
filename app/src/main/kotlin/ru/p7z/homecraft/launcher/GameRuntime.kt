package ru.p7z.homecraft.launcher

import java.io.File

/**
 * Нативный мост к игровому рантайму (Этапы 1–2: OpenJDK/Temurin + gl4es + LWJGL).
 * Библиотека homecraft-rt поднимает JVM через Invocation API и вызывает main класс игры.
 * Если нативные библиотеки ещё не собраны — честный BLOCKED, а не молчаливый краш.
 */
object GameRuntime {
    sealed class RuntimeState {
        data object NativeMissing : RuntimeState()   // .so нет в APK
        data object Ready : RuntimeState()            // можно запускать
        data class Error(val message: String) : RuntimeState()
    }

    private var loadResult: RuntimeState? = null

    fun state(): RuntimeState {
        if (loadResult == null) loadResult = tryLoad()
        return loadResult!!
    }

    private fun tryLoad(): RuntimeState = try {
        System.loadLibrary("homecraft-rt")
        RuntimeState.Ready
    } catch (e: UnsatisfiedLinkError) {
        RuntimeState.NativeMissing
    }

    /** Проверка наличия встроенной JVM (jre/lib/arm64/libjvm.so). */
    fun jvmPresent(root: File): Boolean =
        File(root, "jre/lib/arm64/libjvm.so").exists() ||
                File(root, "jre/lib/server/libjvm.so").exists()

    /**
     * Запуск игры в этом же процессе. Блокирующий — вызывать из отдельного потока.
     * @param javaHome каталог jre, @param classpath строки classpath, @param mainClass точка входа
     * @param args аргументы игры, @param gameDir рабочий каталог Minecraft
     * @return код выхода или описание ошибки
     */
    external fun startGame(
        javaHome: String,
        classpath: String,
        mainClass: String,
        args: Array<String>,
        gameDir: String
    ): Int
}
