package ru.p7z.homecraft.core.servers

import ru.p7z.homecraft.core.ping.ServerPing
import ru.p7z.homecraft.core.ping.ServerStatus
import java.net.InetSocketAddress
import java.net.Socket

/** Один адрес входа на сервер. */
@kotlinx.serialization.Serializable
data class ServerAddress(
    val host: String,
    val port: Int,
    val label: String = host,
    val note: String = ""      // например «из РФ», «playit-туннель»
)

/** Проверка TCP-доступности — вынесена для юнит-тестов. */
fun interface SocketConnector {
    fun connect(host: String, port: Int, timeoutMs: Int): Boolean
}

/**
 * Выбор адреса из списка: первый доступный по TCP.
 * Адреса хранятся в конфиге (не хардкодятся в код) и подставляются в профиль запуска.
 */
object AddressSelector {
    val defaultConnector = SocketConnector { host, port, timeout ->
        try {
            Socket().use { s -> s.connect(InetSocketAddress(host, port), timeout); true }
        } catch (e: Exception) {
            false
        }
    }

    /**
     * Вернуть первый доступный адрес, иначе null.
     * @param checked все проверенные адреса с результатом — для подсказки игроку.
     */
    fun pick(
        addresses: List<ServerAddress>,
        connector: SocketConnector = defaultConnector,
        timeoutMs: Int = 5000
    ): Pair<ServerAddress?, List<Pair<ServerAddress, Boolean>>> {
        val results = addresses.map { it to connector.connect(it.host, it.port, timeoutMs) }
        return results.firstOrNull { it.second }?.first to results
    }

    /** Статус выбранного адреса (онлайн/версия/игроки) через MC ping. */
    fun statusOf(address: ServerAddress, ping: ServerPing = ServerPing()): Pair<ServerAddress, Result<ServerStatus>> =
        address to runCatching { ping.ping(address.host, address.port) }
}
