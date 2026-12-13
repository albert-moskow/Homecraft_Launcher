package ru.p7z.homecraft.launcher.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ru.p7z.homecraft.core.config.AccountMode
import ru.p7z.homecraft.core.config.Renderer
import ru.p7z.homecraft.core.servers.ServerAddress
import ru.p7z.homecraft.launcher.LauncherViewModel
import ru.p7z.homecraft.launcher.Screen

@Composable
fun SettingsScreen(vm: LauncherViewModel) {
    val cfg = vm.config()
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        Text("Настройки", fontSize = 24.sp, fontWeight = FontWeightBold())

        // --- Адреса сервера (список, выбор, добавление своего; НЕ хардкодятся) ---
        Text("Адреса входа на сервер", fontWeight = FontWeightBold(), fontSize = 16.sp)
        cfg.addresses.forEachIndexed { idx, addr ->
            Card(Modifier.fillMaxWidth()) {
                Row(Modifier.padding(10.dp), verticalAlignment = Alignment.CenterVertically) {
                    RadioButton(
                        selected = idx == cfg.selectedAddressIndex,
                        onClick = { vm.updateConfig { it.copy(selectedAddressIndex = idx) } }
                    )
                    Column(Modifier.weight(1f)) {
                        Text("${addr.host}:${addr.port}", fontSize = 14.sp)
                        Text(addr.note.ifEmpty { addr.label }, fontSize = 12.sp, color = Color9AA())
                    }
                    TextButton(onClick = {
                        vm.updateConfig { c -> c.copy(addresses = c.addresses.filterIndexed { i, _ -> i != idx }) }
                    }) { Text("Удалить") }
                }
            }
        }
        AddAddressRow(vm)

        // --- Память 2–4 ГБ ---
        Text("Память: ${cfg.memoryMb} МБ", fontWeight = FontWeightBold(), fontSize = 16.sp)
        Slider(
            value = cfg.memoryMb.toFloat(),
            onValueChange = { v -> vm.updateConfig { it.copy(memoryMb = v.toInt() / 256 * 256) } },
            valueRange = 2048f..4096f,
            steps = 7
        )

        // --- Рендер ---
        Text("Рендер", fontWeight = FontWeightBold(), fontSize = 16.sp)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Renderer.entries.forEach { r ->
                FilterChip(
                    selected = cfg.rendererEnum == r,
                    onClick = { vm.updateConfig { it.copy(renderer = r.name) } },
                    label = { Text(r.name) }
                )
            }
        }

        // --- Аккаунт ---
        Text("Аккаунт", fontWeight = FontWeightBold(), fontSize = 16.sp)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            FilterChip(
                selected = cfg.accountModeEnum == AccountMode.OFFLINE,
                onClick = { vm.updateConfig { it.copy(accountMode = "OFFLINE") } },
                label = { Text("Оффлайн-ник") }
            )
            FilterChip(
                selected = cfg.accountModeEnum == AccountMode.MSA,
                onClick = { vm.updateConfig { it.copy(accountMode = "MSA") } },
                label = { Text("Microsoft") }
            )
        }
        if (cfg.accountModeEnum == AccountMode.OFFLINE) {
            OutlinedTextField(
                value = cfg.nickname,
                onValueChange = { nick -> vm.updateConfig { it.copy(nickname = nick.take(16)) } },
                label = { Text("Ник") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth()
            )
        } else {
            Text(
                "Microsoft-вход (device code) будет запрошен при запуске: код появится на этом экране, " +
                        "введите его на microsoft.com/link.",
                fontSize = 13.sp, color = Color9AA()
            )
        }

        // --- pack.json ---
        OutlinedTextField(
            value = cfg.packUrl,
            onValueChange = { u -> vm.updateConfig { it.copy(packUrl = u) } },
            label = { Text("URL pack.json (синхронизация модов)") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth()
        )

        Button(onClick = { vm.screen.value = Screen.MAIN }) { Text("← Назад") }
    }
}

@Composable
private fun AddAddressRow(vm: LauncherViewModel) {
    var host by remember { mutableStateOf("") }
    var port by remember { mutableStateOf("25565") }
    var note by remember { mutableStateOf("") }
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("Добавить свой адрес", fontSize = 13.sp, color = Color9AA())
            OutlinedTextField(
                value = host, onValueChange = { host = it }, label = { Text("хост") },
                singleLine = true, modifier = Modifier.fillMaxWidth()
            )
            OutlinedTextField(
                value = port, onValueChange = { port = it.filter { c -> c.isDigit() }.take(5) },
                label = { Text("порт") }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.fillMaxWidth()
            )
            OutlinedTextField(
                value = note, onValueChange = { note = it }, label = { Text("подпись (необязательно)") },
                singleLine = true, modifier = Modifier.fillMaxWidth()
            )
            Button(
                onClick = {
                    val p = port.toIntOrNull() ?: 25565
                    if (host.isNotBlank()) {
                        vm.updateConfig { c ->
                            c.copy(addresses = c.addresses + ServerAddress(host.trim(), p, note = note))
                        }
                        host = ""; port = "25565"; note = ""
                    }
                },
                enabled = host.isNotBlank()
            ) { Text("Добавить") }
        }
    }
}

@Composable
fun HelpScreen(vm: LauncherViewModel) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text("Помощь", fontSize = 24.sp, fontWeight = FontWeightBold())
        Help("Не подключается к серверу?", "Проверьте статус вручную на https://millida.net/tools/status-servera — введите адрес homecraft.p7z.ru или vivo-figurine.tun.ply.gg. Если оба недоступны — проблема на стороне сервера, лаунчер не при чём.")
        Help("Из РФ и не заходит?", "Используйте homecraft.p7z.ru (порт 25565) — прямой IP, без VPN.")
        Help("Из другой страны?", "Используйте vivo-figurine.tun.ply.gg (порт 34050) — это playit-туннель. Учтите: UDP для голосового чата может не проходить, тогда голос работать не будет (это не краш).")
        Help("Голосовой чат молчит?", "Simple Voice Chat использует UDP 24454. Через прямой IP он доступен; через туннель — нет. Лаунчер предупредит в логах, игра продолжит работать.")
        Help("Первый запуск", "Нажмите «Подготовить окружение»: скачается клиент 1.21.1 (~25 МБ), библиотеки, ресурсы (~600 МБ суммарно) и моды из pack.json. Файлы кладутся в Android/data/ru.p7z.homecraft.launcher/files/{game,jre,mods,assets}.")
        Help("Сбой скачивания", "Проверьте интернет и нажмите «Повторить» — докачка идёт с того места, где оборвалось, контрольные суммы сверяются по SHA-1.")
        Help("Кик «Incompatible client»", "Сервер обновился на другой патч NeoForge. Проверьте версию в About и сообщите в чат сервера.")
        Button(onClick = { vm.screen.value = Screen.MAIN }) { Text("← Назад") }
    }
}

@Composable
private fun Help(q: String, a: String) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(q, fontWeight = FontWeightBold(), fontSize = 15.sp)
            Text(a, fontSize = 13.sp, color = Color9AA())
        }
    }
}

@Composable
fun AboutScreen(vm: LauncherViewModel) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text("About", fontSize = 24.sp, fontWeight = FontWeightBold())
        Text("Homecraft Launcher 0.1.0", fontSize = 16.sp)
        Text("Minecraft 1.21.1 + NeoForge 21.1.268 • arm64-v8a • minSdk 26", fontSize = 13.sp, color = Color9AA())
        Text(
            "Сторонние компоненты и лицензии:\n" +
                    "• OpenJDK 21 (GPLv2+Classpath) / Eclipse Temurin mobile (GPLv2+Classpath)\n" +
                    "• gl4es (MIT) — трансляция OpenGL 2.x на GLES\n" +
                    "• Zink / Mesa (MIT, части LGPL) — план Б рендера\n" +
                    "• LWJGL 3.3.x (BSD-3) — привязки OpenGL/OpenAL, пересобран для Android\n" +
                    "• SDL2 (zlib) — геймпад и ввод\n" +
                    "• OpenAL Soft (LGPL-2.1) — звук\n" +
                    "• NeoForge (LGPL-3.1, распространяется отдельно, ставится headless-инсталлером)\n" +
                    "• Minecraft-файлы качаются ТОЛЬКО с официальных серверов Mojang (piston-meta/piston-data).\n\n" +
                    "Полный текст — THIRD_PARTY.md в репозитории.",
            fontSize = 13.sp, color = Color9AA()
        )
        Text("Не является продуктом Mojang/Microsoft и не связан с ними.", fontSize = 12.sp, color = Color9AA())
        Button(onClick = { vm.screen.value = Screen.MAIN }) { Text("← Назад") }
    }
}

// короткие алиасы для читаемости
@Composable private fun FontWeightBold() = androidx.compose.ui.text.font.FontWeight.Bold
@Composable private fun Color9AA() = androidx.compose.ui.graphics.Color(0xFF9AA6B2)
