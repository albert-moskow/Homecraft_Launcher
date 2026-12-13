# THIRD_PARTY — сторонние компоненты и лицензии

| Компонент | Версия | Лицензия | Роль |
|---|---|---|---|
| OpenJDK / Eclipse Temurin | 21 | GPLv2 + Classpath Exception | Java-ядро (кросс-сборка под Android arm64) |
| gl4es | 1.1.4 | MIT | Трансляция OpenGL 2.x → GLES2 (рендер Minecraft) |
| Zink / Mesa | — | MIT (частично LGPL) | План Б рендера (опция ANGLE/Zink в настройках) |
| LWJGL | 3.3.x | BSD-3-Clause | Привязки OpenGL/OpenAL из Java, пересобраны для Android |
| SDL2 | 2.30.x | zlib | Геймпад, ввод |
| OpenAL Soft | 1.23.1 | LGPL-2.1 | Звук |
| NeoForge | 21.1.268 | LGPL-3.1 | Мод-платформа (ставится официальным headless-инсталлером с maven.neoforged.net) |
| Kotlin, kotlinx.serialization | 2.0.21 / 1.7.3 | Apache-2.0 | Язык и JSON |
| AndroidX / Jetpack Compose | BOM 2024.10 | Apache-2.0 | UI |

## Что качается и откуда

- Клиент, библиотеки, ресурсы Minecraft — только `piston-meta.mojang.com` /
  `piston-data.mojang.com` / `libraries.minecraft.net` / `resources.download.minecraft.net`
  (launchermeta v2, SHA-1 сверяется на каждый файл).
- NeoForge — `maven.neoforged.net` (инсталлер + SHA-1 с их maven).
- Моды — только URL из pack.json проекта Homecraft (GitHub), SHA-1 сверяется.

## Запреты

- Бинарники и порты PojavLauncher/FCL (JVM, gl4es из их сборок, их .so) —
  не используются ни как основа, ни как артефакты; всё собирается скриптами
  `native/` из апстрим-исходников.
- Никакого контента Mojang в репозитории и APK.

## Тексты лицензий

Тексты распространяются с апстрим-проектами (ссылки на исходники в скриптах
`native/*/build.sh`). GPLv2+CE (OpenJDK), MIT (gl4es, Mesa), BSD-3 (LWJGL),
zlib (SDL2), LGPL-2.1 (OpenAL Soft), LGPL-3.1 (NeoForge), Apache-2.0 (Kotlin/AndroidX).
