# Нативные компоненты — сборка из исходников (Docker + NDK r27)

Все сборки воспроизводимы: фиксированные версии исходников, пути через переменные,
Docker-образ одинаков для всех скриптов. Общий образ и тулчейн — `common.sh`.

Запуск (нужен Docker):

```sh
cd native
./openjdk/build.sh      # Этап 1: Java 21 (arm64) — артефакт jre.tar.gz
./gl4es/build.sh        # Этап 2: трансляция OpenGL → GLES2
./lwjgl/build.sh        # Этап 2: LWJGL 3.3.x для Android (OpenGL + OpenAL привязки)
./sdl2/build.sh         # Этап 6: геймпад/ввод
./openal/build.sh       # Этап 6: звук
```

Артефакты складываются в `native/out/<компонент>/` и копируются скриптом
`install-to-app.sh` в APK-ресурсы приложения (`app/src/main/jniLibs/arm64-v8a`)
или докачиваются при первом запуске (jre.tar.gz через `jreDownloadUrl`).

## Статус

| Компонент | Скрипт | Проверен |
|---|---|---|
| OpenJDK 21 | openjdk/build.sh | BLOCKED: в среде агента нет Docker; скрипт не запускался, час+ сборки |
| gl4es | gl4es/build.sh | не запускался (нет Docker) |
| LWJGL | lwjgl/build.sh | не запускался (нет Docker) |
| SDL2 | sdl2/build.sh | не запускался (нет Docker) |
| OpenAL Soft | openal/build.sh | не запускался (нет Docker) |

## Что нельзя брать из чужих сборок

Бинарники PojavLauncher (их порты JVM, пропатченные .so) использовать запрещено —
и по ТЗ, и по лицензионной чистоте. Всё собирается здесь из апстрим-исходников.
