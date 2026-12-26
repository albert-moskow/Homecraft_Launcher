# Homecraft Launcher — контекст проекта

Самописный лаунчер для моего Minecraft-сервера **Homecraft** (1.21.1, NeoForge 21.1.268, `online-mode=false`). Три фронтенда вокруг одного Go-движка плюс Android-компаньон.

- Каталог: `~/HomecraftLauncher` (git-репозиторий, ветка `main`).
- Публичный репозиторий: https://github.com/albert-moskow/Homecraft_Launcher
- Готовые сборки: https://github.com/albert-moskow/Homecraft_Launcher/releases/tag/v1.0.0 (`.exe`, `.apk`, `.dmg` + `.sha256`).
- Исходное состояние до переписывания — коммит `86e3a95`, если нужно сравнить.

## Что делает

Скачивает Java 21 (Temurin), официальный клиент 1.21.1, NeoForge 21.1.268, библиотеки и ресурсы, кладёт серверный снимок модов из `bundle.zip`, затем запускает игру сразу на нужный сервер. Игроку остаётся ник, регион и память — Prism, официальный лаунчер и заранее установленная Java не нужны.

Адреса: `homecraft.p7z.ru` (из РФ, по умолчанию), `vivo-figurine.tun.ply.gg` (не из РФ, порт приходит из DNS SRV), старый `192.168.1.149:25565` мигрирует автоматически. Проверка статуса на сайте — `millida.net/tools/status-servera`.

## Состав

| Файл | Роль |
|---|---|
| `launcher.go` | Движок: загрузка, проверка хешей, распаковка, аргументы JVM, запуск. Тег `!macsetup` |
| `main_windows.go` | Интерфейс Windows: нативный Win32 без CGO и WebView2. Тег `windows` |
| `main_darwin.go` | Движок macOS: команды `--play`, `--prepare`, `--install`. Тег `darwin && !macsetup` |
| `setup_mac.go` | Установщик `.dmg` с вложенным `.app`. Тег `darwin && macsetup` |
| `setup_windows.go` | Установщик EXE: копирование в `%LOCALAPPDATA%`, ярлыки через PowerShell |
| `launcher_mac.applescript` | Диалоги Mac (выбор региона, ник, память) |
| `lock_darwin.go`, `lock_other.go`, `platform_other.go` | Блокировка повторного запуска, скрытие консоли |
| `export_pack.py` | Снимок серверных `mods/*.jar` в bundle на сервере из `~/mc/data`. **AutoModpack в снимок не входит — запрещено.** |
| `android/` | Приложение-компаньон (Gradle 8.11.1 + AGP 8.7.3 + Kotlin 2.0.21) |

Android: `package ru.p7z.homecraft.companion`, `minSdk 26`, `compileSdk 35`. `ServerPing.kt` — проверка сервера по протоколу Java Edition (TCP + SRV через DNS-over-HTTPS), `MainActivity.kt` — экран. Сам клиент на Android запускает PojavLauncher (`net.kdt.pojavlaunch`); наше приложение только готовит данные, качает установщик NeoForge (с проверкой SHA-1) и открывает его.

## Сборка и проверки

```sh
export PATH=/opt/homebrew/bin:$PATH
go test -count=1 ./...                     # движок, валидация входа, снимок модов
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-H=windowsgui -s -w' -o dist/HomecraftLauncher.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-H=windowsgui -s -w -X main.setupBuild=yes' -o dist/HomecraftSetup.exe .
bash build-mac.sh                           # dist/macos/HomecraftSetup.dmg
bash build-android.sh                       # dist/android/Homecraft.apk
(cd android && ./gradlew testDebugUnitTest) # протокол проверки сервера на JVM
```

Тулчейн на этом Mac: Go 1.27 (`/opt/homebrew/bin/go`), JDK 17 (`/usr/libexec/java_home -v 17`), Android SDK (`/opt/homebrew/share/android-commandlinetools`), `adb` из Homebrew.

## Грабли, на которые уже наступали

* **`bundle.zip` (118 МБ) в git не входит** (`*.zip` в `.gitignore`) — без него Go-сборки не проходят из-за `//go:embed`. Новый снимок: `python3 export_pack.py > bundle.new.zip` **на сервере из `~/mc/data`**, проверить и положить в проект как `bundle.zip`.
* В одном пакете два `main()` — сборки разведены тегами (`macsetup`, `!macsetup`). Без тегов macOS вообще не компилируется.
* `dist/` в `.gitignore`: бинарники распространяются только через GitHub Release.
* `.dmg` весит ~460 МБ, потому что снимок модов вложен дважды — по разу на каждую архитектуру. Если станет мешать, вынести `bundle.zip` из бинарника в ресурсы `.app`.
* Подпись Android: `android/keystore/homecraft.jks` + `android/keystore.properties` (оба вне репозитория). Без них соберётся debug-вариант, который нельзя обновлять поверх релиза. Ключ менять нельзя — иначе обновление потребует переустановки.
* Windows-сборка **не проверена на реальной Windows** (на Mac нет ни Windows, ни Wine): проверены только компиляция и структура PE. Ошибки искать в `%LOCALAPPDATA%\HomecraftLauncher\minecraft.log` и `neoforge-install.log`.
* Android-сборка **не проверена на живом устройстве** (`adb devices` пуст): установка — `adb install -r dist/android/Homecraft.apk`, запуск — `adb shell am start -n ru.p7z.homecraft.companion/.MainActivity`, скриншот — `adb exec-out screencap -p > /tmp/hc.png`.
* Первый запуск требует интернета: Java + клиент + ресурсы ≈ 600 МБ. Повторный запуск берёт проверенные файлы из кэша по SHA-1.
* EXE/DMG/APK не подписаны доверенными ключами: SmartScreen, Gatekeeper и «неизвестный источник» на Android предупредят.
* Microsoft-вход не реализован — сервер работает по нику (`online-mode=false`).
* На Android часть клиентских модов (Sodium) нестабильна, память — не больше 4 ГБ.

## Решения

* **2026-11-29** — Windows-лаунчер переписан с нуля (прежняя версия от 19 ноября признана неудачной, её код удалён). Основа — мак-логика: ник → регион → память → «Играть».
* **2026-11-29** — Android сделан как приложение-компаньон (вариант B), а не форк PojavLauncher и не Geyser/Bedrock: полный Java-клиент на телефоне всё равно требует PojavLauncher, а форк тянул бы NDK, GPLv3-обязательства и ~200 МБ APK.
* **2026-11-29** — сборка macOS починена: теги сборки и `build-mac.sh`, который ссылался на несуществующий файл.
* **2026-11-29** — в приложении найден и исправлен баг: `trim()` на каждом фрагменте MOTD съедал пробелы («Homecraft| …»). Исправлено, APK в релизе перезалит.

## Правила работы

* Не хранить в этом файле пароли и токены; пароль keystore — только в `android/keystore.properties`.
* Пользователь тестирует сборки сам на трёх платформах — правки делать по его логам и скриншотам, не «по предположениям».
* Не ломать рабочую мак-часть ради улучшений Windows/Android; движок общий, изменения в `launcher.go` проверять на всех трёх сборках.
* При смене решений дописывать раздел «Решения» с датой.


## 2026-11-29 — сервер молча обновил NeoForge (важно!)

Сервер 27 ноября при ночном рестарте сам обновился с NeoForge 21.1.267 на 21.1.268 (образ itzg подтягивает свежий патч: в `~/mc/data/.neoforge-manifest.json` стало `forgeVersion: 21.1.268`). Клиенты лаунчера с 21.1.267 кикались: «Incompatible client! Please use NeoForge 21.1.268» — внешне это разрыв соединения в фазе configuration.

Исправлено: клиент ставит NeoForge 21.1.268 (launcher.go, Android `MainActivity.kt`, SHA1 `616fbe33217edd12e7a74b0264176efa831a1cdd`), все сборки в релизе v1.0.0 перезалиты.

**Грабли на будущее:** образ itzg при рестарте может молча подтянуть более новый патч NeoForge — версии клиента в лаунчере и сервера надо сверять при любом inexplicable кике в фазе configuration.

* **Грабля №2 (29.11):** при смене `neo` в `launcher.go` нужно менять и `installerHash` (SHA-1 установщика с maven.neoforged.net, файл `*.jar.sha1`) — иначе лаунчер качает правильный файл и отвергает его («download checksum or length mismatch»). Проверено на практике 29.11.


## 2026-11-29 — кик «Channel ... failed to connect» из bundle.zip

Клиент лаунчера нёс моды `Sable` и `Let it Walk!`, которых нет на сервере: их обязательные сетевые каналы давали кик «This channel is missing on the server side, but required on the client». Оба JAR удалены из `bundle.zip` (теперь 22 мода), тест `TestModBundle` обновлён. Проверено на сервере: и `~/mc/packrepo/mods`, и раздача AutoModpack (`host-modpack/main/mods` — только клиентские оптимизации: Sodium, ModernFix и т.п.) этих модов не содержат.

**Правило:** в `bundle.zip` кладутся только моды, присутствующие на сервере (или чисто клиентские, не регистрирующие сетевых каналов). При новом снимке через `export_pack.py` сверять список.

## ПРАВИЛО: AutoModpack в PC-сборке быть не должно (2026-12-04)

В PC-версиях лаунчера (Windows EXE, macOS DMG) **AutoModpack отсутствует и присутствовать не должен** — ни его bootstrap-JAR (`automodpack-*.jar`), ни моды из его manifest. Бандл — это ровно серверный снимок `mods/*.jar`, который собирает `export_pack.py`; скрипт сам падает, если в `mods` найден JAR с «automodpack» в имени. `cleanupRemovedMods` в `launcher.go` при каждом запуске удаляет остатки `automodpack-*.jar` со старых установок. При любом новом снимке и правках бандла проверять: `strings.Contains(имя, "automodpack")` — стоп. Исключений нет.

## 2026-11-29 — Windows-интерфейс v2, протестирован на реальной машине (релиз v1.0.2)

Windows-интерфейс переписан по образцу macOS: диалоговый поток «Регион → Ник → Играть» вместо формы с группами и прогресс-баром; память фиксирована «4». Запуск игры — отдельным процессом `--play`, интерфейс сразу закрывается.

Протестировано на настоящей Windows 10 (DESKTOP-7VIBH2P) через SSH: 5 итераций «запуск → правка». Регион-диалог, ник с подстановкой сохранённого, «Назад», защита от второго запуска, и финальный прогон: игра запустилась и вошла на сервер (voice chat подключился, «main menu to in-game 9.5 s»).

**Грабли №3 (29.11, Windows):** двойной захват `session.lock` — `lockRoot` вызывался и в `main` (--play), и внутри `play()`. На Windows второй `CreateFile` с share=0 в том же процессе даёт sharing violation → «Homecraft уже запущен.» при первом же запуске. Лок — только в точке входа; из `play()` убран (на macOS flock работал бы так же криво, просто не был перепроверен).

**Грабли №4 (29.11):** чистка устаревших модов (Sable/Let it Walk) была внутри `installMods`, а та — под проверкой stamp `.homecraft-bundle`. Старые сборки записали stamp с тем же бандлом → чистка никогда не выполнялась, моды оставались и кикали. Теперь `cleanupRemovedMods` выполняется при каждом запуске до проверки stamp.

**Грабли №5 (29.11):** sshd на этой машине не работает ни службой (1067), ни через schtasks; работает только ручной запуск `& 'C:\Windows\System32\OpenSSH\sshd.exe' -E <log>` в консоли пользователя. Процессы, запущенные через SSH-сессию, умирают при разрыве — долгоживущие GUI-программы запускать через `schtasks /create /tn ... /run` (задача «HomecraftTest» на `C:\Users\pc\launcher-test.exe`). Эмуляция кликов — `win-click.ps1 -id <ID>` (WM_COMMAND), перечисление контролов — `win-controls.ps1`.

AutoModpack при смене набора модов показывает своё окно «Restart your game!» и ждёт перезапуска игры — это норма, второй запуск проходит без окна. *(С 04.12.2026 устарело для PC: AutoModpack из PC-сборки удалён, см. правило выше; строка оставлена как история.)*

## 2026-11-30 — релиз v1.0.3: дизайн HomeCraft.app

Эталон дизайна — `~/Downloads/HomeCraft.app` (SwiftUI v1.6.9, из репо `albert-moskow/Homecraft`, декомпилирован: LauncherModel, ServerRoute.Probe с пингами, CustomMods, VersionMeta; исходников нет — бинарь стрипнут).

- **Mac:** в релиз залит `HomeCraft-macOS.dmg` с этим самым `.app` как есть (v1.6.9). Внимание: его движок качает модпак из `albert-moskow/Homecraft` (pack.json, NeoForge 21.1.267 в pack.json на момент заливки!) — при кике «Incompatible client» обновить pack.json в том репо.
- **Windows:** `main_windows.go` переписан в третьей раз — одно тёмное окно 900x552, вся отрисовка GDI+ (куб из `cube.png` через go:embed, градиентная «Играть», пилюли, лог-панель, автопинг TCP 25565, выбор сервера по отклику). **На реальной машине не проверен** — sshd упал до теста; движок (--play/--prepare/lock/setup) не менялся. Риг для проверки: schtasks «HomecraftTest» + клики по координатам (кнопки теперь не WM_COMMAND, а хит-тест в wndProc: play 330,250 240x56; settings 748,22 132x30; log 758,504 122x28 — логические пиксели).
- **Android:** только версия 1.0.3, дизайн не менялся.
* **2026-12-04** — AutoModpack полностью исключён из PC-сборок: `export_pack.py` теперь снимает серверные `mods/*.jar` напрямую (и падает, если в них AutoModpack), `cleanupRemovedMods` вычищает `automodpack-*.jar` со старых установок, `TestModBundle` запрещает такие JAR в бандле. Android не менялся. Оптимизационные моды (Sodium, ModernFix и т.п.) входят в серверный снимок как обычные серверные/клиентские моды нужных версий.

## 2026-12-27 — Mac-сборка v1.0.4 из Linux (кросс-компиляция, без Mac)

Контекст: у игрока-макбука (Apple M1) клиент из `HomeCraft-macOS.dmg` (SwiftUI v1.6.9, v1.0.3) застрял на NeoForge 21.1.267 — приложение ставит NeoForge один раз и не перевыставляет его при смене `neoForgeVersion` в pack.json → кик «Incompatible client! Please use NeoForge 21.1.268», а заодно не подтянул моды 1.0.16 (TaCZ и пр.).

Собрано и залито в релиз v1.0.4: **HomecraftLauncher-mac.zip** (+ .sha256, sums.txt дополнен) — универсальный движок (arm64+amd64, общий Go-код 1.0.4: NeoForge 268, моды из pack.json, корень `~/Library/Application Support/HomecraftLauncher` — свежая установка ~600 МБ, старый корень HomeCraft не трогается).

Как собрано без Mac (окружение Linux): Go 1.26 → `GOOS=darwin GOARCH={arm64,amd64} CGO_ENABLED=0 go build -trimpath -ldflags='-s -w'`; универсальный бинарник склеен скриптом на python (fat Mach-O: magic 0xCAFEBABE, cputype arm64=0x100000C/sub 0, x86_64=0x10000007/sub 3, align 2^14 — `file` подтверждает оба среза); `.app` упакован python-zipfile с правами 0755/0644 (аналог `ditto -c -k`); заливка — `gh release upload v1.0.4 --clobber` на mc-server (gh авторизован там). DMG/установщик macsetup так и не собран — zip хватает, приложение ставится перетаскиванием в ~/Applications. DMG v1.0.1 и HomeCraft-macOS.dmg v1.0.3 в релизах устарели — не ссылаться на них.

**Правило:** при смене `neo`/логики установки пересобирать и mac-zip, иначе мак-пользователи остаются на старой версии NeoForge.
