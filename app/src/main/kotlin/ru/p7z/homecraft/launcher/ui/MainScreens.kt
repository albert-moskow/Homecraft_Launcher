package ru.p7z.homecraft.launcher.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import ru.p7z.homecraft.launcher.LauncherLog
import ru.p7z.homecraft.launcher.LauncherViewModel
import ru.p7z.homecraft.launcher.PrepState
import ru.p7z.homecraft.launcher.Screen

private val Dark = Color(0xFF101418)
private val Panel = Color(0xFF1A2027)
private val Accent = Color(0xFF4CAF6D)
private val Warn = Color(0xFFF2B23E)

@Composable
fun HomecraftApp(vm: LauncherViewModel) {
    MaterialTheme(
        colorScheme = darkColorScheme(
            background = Dark, surface = Panel, primary = Accent,
            onBackground = Color(0xFFE6EAEF), onSurface = Color(0xFFE6EAEF)
        )
    ) {
        Surface(Modifier.fillMaxSize()) {
            when (vm.screen.value) {
                Screen.MAIN -> MainScreen(vm)
                Screen.SETTINGS -> SettingsScreen(vm)
                Screen.LOGS -> LogsScreen(vm)
                Screen.HELP -> HelpScreen(vm)
                Screen.ABOUT -> AboutScreen(vm)
            }
        }
    }
}

@Composable
private fun NavButtons(vm: LauncherViewModel) {
    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        @Composable fun nav(label: String, target: Screen) = OutlinedButton(
            onClick = { vm.screen.value = target },
            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp)
        ) { Text(label, maxLines = 1, softWrap = false, fontSize = 14.sp) }
        nav("Логи", Screen.LOGS)
        nav("Настройки", Screen.SETTINGS)
        nav("Помощь", Screen.HELP)
        nav("About", Screen.ABOUT)
    }
}

@Composable
fun MainScreen(vm: LauncherViewModel) {
    val status = vm.status.value
    val statusError = vm.statusError.value
    val voice = vm.voiceWarning.value
    val prep = vm.prepState.value
    val cfg = vm.config()

    LaunchedEffect(Unit) { vm.refreshStatus() }

    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        Text("Homecraft", fontSize = 32.sp, fontWeight = FontWeight.Bold, color = Accent)
        Text("Minecraft 1.21.1 + NeoForge 21.1.268", fontSize = 14.sp, color = Color(0xFF9AA6B2))

        // Статус сервера (MC ping)
        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                when {
                    status != null -> {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(Modifier.size(10.dp).background(Accent, MaterialTheme.shapes.small))
                            Spacer(Modifier.width(8.dp))
                            Text("Онлайн — ${status.versionName}", fontWeight = FontWeight.SemiBold)
                        }
                        Text("Игроки: ${status.playersOnline}/${status.playersMax}")
                        Text(status.motd, fontSize = 13.sp, color = Color(0xFF9AA6B2))
                    }
                    statusError != null -> {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(Modifier.size(10.dp).background(Warn, MaterialTheme.shapes.small))
                            Spacer(Modifier.width(8.dp))
                            Text("Сервер недоступен", fontWeight = FontWeight.SemiBold)
                        }
                        Text(statusError, fontSize = 13.sp)
                        Button(onClick = {
                            vm.autoSelectAddress()
                            vm.refreshStatus()
                        }) { Text("Переключить на доступный адрес") }
                    }
                    else -> Text("Проверка статуса…", color = Color(0xFF9AA6B2))
                }
                Text("Адрес: ${cfg.selectedAddress?.host}:${cfg.selectedAddress?.port} (${cfg.selectedAddress?.label})",
                    fontSize = 12.sp, color = Color(0xFF9AA6B2))
            }
        }

        voice?.let {
            Card(colors = CardDefaults.cardColors(containerColor = Color(0x33F2B23E))) {
                Text(it, Modifier.padding(12.dp), fontSize = 13.sp)
            }
        }

        // Прогресс подготовки окружения
        when (prep) {
            PrepState.RUNNING -> {
                Text(vm.prepMessage.value, fontSize = 14.sp)
                if (vm.prepProgress.value >= 0) {
                    LinearProgressIndicator(
                        progress = { vm.prepProgress.value },
                        Modifier.fillMaxWidth()
                    )
                } else {
                    LinearProgressIndicator(Modifier.fillMaxWidth())
                }
            }
            PrepState.ERROR -> {
                Card(colors = CardDefaults.cardColors(containerColor = Color(0x33F24E4E))) {
                    Text(vm.prepMessage.value, Modifier.padding(12.dp), fontSize = 13.sp)
                }
                Button(onClick = { vm.prepareEnvironment() }, modifier = Modifier.fillMaxWidth()) {
                    Text("Повторить")
                }
            }
            PrepState.DONE -> Text("Окружение готово ✓", color = Accent)
            PrepState.IDLE -> {}
        }

        Button(
            onClick = { vm.launchGame() },
            enabled = prep != PrepState.RUNNING && vm.gameRunning.value.not(),
            modifier = Modifier.fillMaxWidth().height(64.dp),
            colors = ButtonDefaults.buttonColors(containerColor = Accent, contentColor = Color.Black)
        ) {
            Text(
                when {
                    vm.gameRunning.value -> "ИГРА ЗАПУЩЕНА…"
                    prep == PrepState.DONE -> "ИГРАТЬ"
                    else -> "ИГРАТЬ (сначала подготовка)"
                },
                fontSize = 20.sp, fontWeight = FontWeight.Bold
            )
        }

        if (prep == PrepState.IDLE) {
            Button(onClick = { vm.prepareEnvironment() }, modifier = Modifier.fillMaxWidth()) {
                Text("Подготовить окружение (скачать клиент, NeoForge, моды)")
            }
        }

        vm.gameExitMessage.value?.let {
            Text(it, fontSize = 13.sp, color = Color(0xFF9AA6B2))
        }

        Spacer(Modifier.height(8.dp))
        NavButtons(vm)
    }
}

@Composable
fun LogsScreen(vm: LauncherViewModel) {
    // реальное время: перечитываем кольцевой буфер
    var lines by remember { mutableStateOf(LauncherLog.lines) }
    LaunchedEffect(Unit) {
        while (true) {
            lines = LauncherLog.lines
            delay(500)
        }
    }
    Column(Modifier.fillMaxSize().padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text("Логи", fontWeight = FontWeight.Bold)
        Card(Modifier.fillMaxSize()) {
            LazyColumn(Modifier.padding(10.dp)) {
                items(lines) { line ->
                    Text(
                        line,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        color = if (line.contains("ОШИБКА")) Color(0xFFF27B7B)
                        else if (line.contains("ПРЕДУПРЕЖДЕНИЕ")) Warn
                        else Color(0xFFB9C2CC)
                    )
                }
            }
        }
        Button(onClick = { vm.screen.value = Screen.MAIN }) { Text("← Назад") }
    }
}
