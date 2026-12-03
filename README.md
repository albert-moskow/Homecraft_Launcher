# Homecraft Launcher

Три сборки одного проекта вокруг сервера Homecraft (Minecraft 1.21.1, NeoForge 21.1.268). В PC-сборках (Windows, macOS) AutoModpack отсутствует — моды это серверный снимок из `bundle.zip`; держать там AutoModpack запрещено.

| Платформа | Что получает игрок | Файл |
|---|---|---|
| Windows 10/11 x64 | Свой лаунчер: ник, регион, память → «Играть». Java, клиент и моды скачивает сам | `HomecraftSetup.exe` |
| macOS 12+ (Apple Silicon и Intel) | То же самое, нативные диалоги | `HomecraftSetup.dmg` |
| Android 8+ | Приложение-компаньон: ник, регион, проверка сервера, установщик NeoForge, запуск PojavLauncher | `Homecraft.apk` |

## Скачать

Готовые файлы — в [последнем релизе](../../releases/latest), рядом с каждым лежит `.sha256`:

* Windows: `HomecraftSetup.exe` (установка и первый запуск) или `HomecraftLauncher.exe` (без установки);
* Android: `Homecraft.apk`;
* macOS: `HomecraftSetup.dmg`.

Сборка из исходников описана в конце файла; для неё нужен `bundle.zip` со снимком модов (118 МБ, в репозиторий не входит — см. «Проверки»).

## Windows

1. Перешлите игроку `dist/HomecraftSetup.exe` и запустите его.
2. Установщик без прав администратора копирует лаунчер в `%LOCALAPPDATA%\HomecraftLauncher`, создаёт ярлыки на рабочем столе и в меню «Пуск», открывает лаунчер и сразу скачивает Java 21, клиент и моды.
3. Введите ник (тот же, что раньше, если уже играли), выберите **Из РФ** (`homecraft.p7z.ru`) или **Не из РФ** (`vivo-figurine.tun.ply.gg`) и нажмите **Играть** — как в macOS-версии, память фиксирована (4 ГБ).
4. **Проверить статус** копирует адрес и открывает страницу проверки; **Выход** закрывает лаунчер.

Игровые файлы, настройки и журналы (`neoforge-install.log`, `minecraft.log`) лежат в `%LOCALAPPDATA%\HomecraftLauncher`. Обычная папка `.minecraft` не затрагивается. Для переустановки закройте лаунчер. EXE не подписан, поэтому Windows может показать SmartScreen. SHA-256 записан рядом с файлом. Для запуска без установки есть `dist/HomecraftLauncher.exe`.

Интерфейс — нативный Win32 без внешних библиотек: один поток, никакого WebView2 и CGO. Поэтому EXE собирается с любого хоста одной командой.

## macOS

`GO=/путь/к/go bash build-mac.sh` (Go 1.26+, `lipo`, `hdiutil`) собирает универсальный `.dmg` для Apple Silicon и Intel. Установщик самоустанавливающийся: создаёт `~/Applications/Homecraft Launcher.app` и показывает диалог выбора региона и ввода ника. Игровые файлы находятся в `~/Library/Application Support/HomecraftLauncher`. Без подписи Apple Developer ID Gatekeeper покажет предупреждение.

## Android

Java Edition на телефоне запускает не наше приложение: этим занимается PojavLauncher (открытый проект, net.kdt.pojavlaunch). `Homecraft.apk` — компаньон, который снимает с игрока всю рутину:

* ник с проверкой и кнопкой «Скопировать»;
* регион → готовый адрес, кнопка копирования;
* реальная проверка сервера по протоколу Java Edition (TCP + SRV через DNS-over-HTTPS для международного адреса): онлайн, слоты, версия;
* «Скачать установщик NeoForge 21.1.268» — файл кладётся в общие «Загрузки» и проверяется по SHA-1;
* «Установить PojavLauncher» и «Открыть PojavLauncher»;
* инструкция из пяти шагов прямо на экране.

Дальше моды докачивает AutoModpack при первом подключении, поэтому архив сборки в APK не нужен.

Сборка: `bash build-android.sh` (нужны JDK 17, Android SDK с `platforms;android-35` и `build-tools;35.0.0`). Подпись берётся из `android/keystore.properties` и `android/keystore/homecraft.jks`; оба файла вне репозитория. Без них соберётся debug-вариант, который нельзя обновлять поверх релиза.

## Проверки

```sh
go test ./...                                   # движок, валидация входа, снимок модов
(cd android && ./gradlew testDebugUnitTest)      # протокол проверки сервера на JVM
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-H=windowsgui -s -w' -o dist/HomecraftLauncher.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-H=windowsgui -s -w -X main.setupBuild=yes' -o dist/HomecraftSetup.exe .
bash build-mac.sh
bash build-android.sh
```

`bundle.zip` содержит исходные JAR-файлы (24 мода из снимка серверной сборки). Новый снимок собирается командой `python3 export_pack.py > bundle.new.zip` **на сервере из `~/mc/data`**, затем проверенный ZIP переносится в проект под именем `bundle.zip`.

## Ограничения

* Microsoft-вход не реализован: режим по нику рассчитан на сервер с `online-mode=false`.
* Windows- и Android-сборки не подписаны доверенными ключами: SmartScreen и «Установка из неизвестного источника» предупредят.
* Android: часть клиентских модов (в частности Sodium) на телефонах работает нестабильно — при падении игры удаляйте проблемный JAR. Память в PojavLauncher ставьте не больше 4 ГБ.
* Универсальный `.dmg` весит ~460 МБ: снимок модов вложен в движок дважды, по разу на каждую архитектуру. Если это мешает раздаче, разумно вынести `bundle.zip` из бинарника в ресурсы приложения.
* Первый запуск требует интернета: скачиваются Java 21, клиент 1.21.1, NeoForge и ресурсы (~600 МБ).
