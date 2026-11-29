# Homecraft Launcher

Самописный лаунчер для Windows 10/11 x64. Интерфейс — нативный Win32, загрузка и запуск — на Go. Prism, официальный Minecraft Launcher и заранее установленная Java не нужны.

1. Перешлите игроку только `dist/HomecraftSetup.exe` и запустите его на Windows. Установщик без прав администратора копирует лаунчер в `%LOCALAPPDATA%\HomecraftLauncher`, добавляет ярлыки на рабочий стол и в меню «Пуск», открывает лаунчер и автоматически загружает игру. Для переустановки сначала закройте лаунчер. Для запуска без установки есть отдельный `dist/HomecraftLauncher.exe`.
2. Введите свой игровой ник (тот же, что раньше, если уже играли на сервере).
3. Выберите **Из РФ** (`homecraft.p7z.ru`, по умолчанию) или **Не из РФ** (`vivo-figurine.tun.ply.gg`). VPN не нужен. Международный адрес использует DNS SRV, поэтому порт вручную указывать не надо.
4. Нажмите **Играть**. Чтобы проверить сервер, нажмите **Проверить на Millida**, вставьте нужный адрес на сайте и выберите **Java**.

## macOS

На Mac создайте установщик `.dmg` для Apple Silicon и Intel: `GO=/путь/к/go bash build-mac.sh` (Go 1.26+, `lipo`, `hdiutil`). Установщик самоустанавливающийся: при открытии создаёт `~/Applications/Homecraft Launcher.app` и показывает нативный диалог выбора региона и ввода ника; первый запуск сразу скачивает Java, игру и моды. Без административных прав и Xcode. Игровые файлы находятся в `~/Library/Application Support/HomecraftLauncher`. Неподписанный `.dmg` может вызвать предупреждение Gatekeeper; для широкой раздачи без предупреждений нужна подпись Apple Developer ID и нотарификация.

На первом запуске нужен интернет: лаунчер скачивает Java 21, официальный клиент Minecraft 1.21.1, NeoForge 21.1.267 и игровые ресурсы. 24 мода из снимка текущей серверной сборки, включая AutoModpack, встроены в EXE. Дальнейшую синхронизацию сборки выполняет AutoModpack при подключении. Microsoft-вход не реализован: режим по нику предназначен для текущего Homecraft с `online-mode=false`.

Игровые файлы, настройки и журналы (`neoforge-install.log`, `minecraft.log`) находятся в `%LOCALAPPDATA%\HomecraftLauncher`. Обычная папка `.minecraft` не затрагивается. EXE не подписан; Windows может показать уведомление SmartScreen. SHA-256 бинарника записан рядом с ним.

## Сборка

Нужен Go 1.26+. `bundle.zip` содержит исходные JAR-файлы; новый снимок можно собрать командой `python3 export_pack.py > bundle.new.zip` **на сервере из `~/mc/data`** (путь к скрипту укажите явно), затем перенести проверенный ZIP в проект под именем `bundle.zip`. Снимок предназначен для этого сервера: проверьте лицензии модов перед публичным распространением.

```sh
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-H=windowsgui -s -w' -o dist/HomecraftLauncher.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-H=windowsgui -s -w -X main.setupBuild=yes' -o dist/HomecraftSetup.exe .
```
