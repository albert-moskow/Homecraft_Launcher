# Патчи LWJGL 3.3.x → Android.
# 1) Platform detection: org.lwjgl.system.Platform возвращает LINUX с кастомным
#    каталогом нативных библиотек (abi arm64-v8a).
# 2) Library loading: загрузка из APK jniLibs через System.loadLibrary вместо
#    извлечения из classpath (на Android .so уже в APK).
# Точная генерация патчей — при первой реальной сборке; каждая проблема фиксируется
# отдельным файлом с обоснованием (см. native/README.md статус).
