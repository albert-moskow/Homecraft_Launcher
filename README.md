# Homecraft Launcher (Android)

Собственный Android-лаунчер для сервера **Homecraft**: Minecraft Java Edition
1.21.1 + NeoForge 21.1.268, arm64-v8a. Свой код — без PojavLauncher/FCL и их
артефактов в любой роли.

## Сборка

```sh
# нужен JDK 17 и Android SDK (minSdk 26 / targetSdk 35)
gradle :app:assembleDebug        # app/build/outputs/apk/debug/app-debug.apk
gradle :core:test                # юнит-тесты движка
```

CI (GitHub Actions) собирает APK на каждый push; нативные компоненты — по
`workflow_dispatch` (Docker + NDK r27, см. `native/README.md`).

## Первый запуск

1. «Подготовить окружение»: клиент 1.21.1, библиотеки и ресурсы — только
   с официальных серверов Mojang (piston-meta), с проверкой SHA-1 и докачкой
   после обрыва; NeoForge 21.1.268 — headless-инсталлером через встроенное ядро;
   моды — по pack.json (`{files:[{path,url,sha1,size,side}], version}`):
   докачиваются только изменённые, лишние удаляются.
2. Java-ядро: идёт в APK/докачивается при первом запуске (`jreDownloadUrl`).
3. «ИГРАТЬ» — профиль собирается из JSON версии, адрес сервера берётся из конфига.

## Оффлайн-режим

Сервер работает с `online-mode=false`: в настройках включите «Оффлайн-ник» и
задайте ник. UUID считается по стандарту оффлайн-режима (UUIDv3 от имени).
Microsoft-вход (device code flow) доступен переключателем в настройках.

## Адреса сервера (по умолчанию, меняются без пересборки APK)

| Адрес | Для кого | Голос (UDP 24454) |
|---|---|---|
| homecraft.p7z.ru:25565 | из РФ, без VPN | работает |
| vivo-figurine.tun.ply.gg:34050 | из других стран, playit | может не работать — предупреждение в логах |

Оба хранятся в `launcher-config.json` (`/Android/data/ru.p7z.homecraft.launcher/files/`),
выбор — первый доступный по TCP; свой адрес можно добавить в настройках.
Ручная проверка статуса: https://millida.net/tools/status-servera.

## Файловая схема

```
/Android/data/ru.p7z.homecraft.launcher/files/
├── game/    versions, libraries
├── jre/     встроенное Java 21 (libjvm.so и т.д.)
├── mods/    моды из pack.json
├── assets/  ресурсы Minecraft
└── logs/    launcher.log (экран «Логи» показывает его же в реальном времени)
```

## Структура репозитория

```
app/     Compose UI, GameRuntime (JNI), конфиг, ViewModel
core/    чистый Kotlin: launchermeta, pack.json, MC ping, адреса, MSA — 34 теста
native/  Docker-скрипты: OpenJDK 21, gl4es, LWJGL, SDL2, OpenAL Soft (NDK r27)
docs/    PLAN.md — этапы, риски, план Б
```

## Лицензии

Сторонние компоненты и лицензии — `THIRD_PARTY.md`. Minecraft-контент
качается только с серверов Mojang. Лаунчер не связан с Mojang/Microsoft.
