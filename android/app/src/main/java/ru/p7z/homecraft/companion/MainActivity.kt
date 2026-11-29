package ru.p7z.homecraft.companion

import android.Manifest
import android.app.DownloadManager
import android.content.BroadcastReceiver
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.text.Editable
import android.text.TextWatcher
import android.widget.Button
import android.widget.EditText
import android.widget.RadioButton
import android.widget.TextView
import android.widget.Toast
import androidx.appcompat.app.AppCompatActivity
import androidx.core.app.ActivityCompat
import androidx.core.content.ContextCompat
import java.security.MessageDigest

/**
 * Приложение-компаньон для Android. Java Edition на телефоне запускает не оно:
 * этим занимается PojavLauncher. Задача этого экрана — не дать игроку
 * запутаться в адресах, версиях и установщике NeoForge.
 */
class MainActivity : AppCompatActivity() {

    companion object {
        private const val ADDRESS_RU = "homecraft.p7z.ru"
        private const val ADDRESS_WORLD = "vivo-figurine.tun.ply.gg"
        private const val NEOFORGE_VERSION = "21.1.268"
        private const val NEOFORGE_URL =
            "https://maven.neoforged.net/releases/net/neoforged/neoforge/$NEOFORGE_VERSION/neoforge-$NEOFORGE_VERSION-installer.jar"
        private const val NEOFORGE_SHA1 = "616fbe33217edd12e7a74b0264176efa831a1cdd"
        private const val NEOFORGE_FILE = "neoforge-$NEOFORGE_VERSION-installer.jar"
        private const val POJAV_PACKAGE = "net.kdt.pojavlaunch"
        private const val POJAV_URL = "https://github.com/PojavLauncherTeam/PojavLauncher/releases/latest"
        private const val MILLIDA_URL = "https://millida.net/tools/status-servera"

        private const val PREFS = "homecraft"
        private const val KEY_NICK = "nick"
        private const val KEY_REGION = "region"
        private const val KEY_DOWNLOAD = "downloadId"
        private const val REQUEST_WRITE = 1

        private val NICK = Regex("^[A-Za-z0-9_]{3,16}$")
    }

    private lateinit var nickInput: EditText
    private lateinit var nickHint: TextView
    private lateinit var addressText: TextView
    private lateinit var statusText: TextView
    private lateinit var ru: RadioButton
    private lateinit var world: RadioButton
    private lateinit var copyAddress: Button
    private lateinit var checkServer: Button

    private val prefs by lazy { getSharedPreferences(PREFS, Context.MODE_PRIVATE) }

    /** DownloadManager шлёт ACTION_DOWNLOAD_COMPLETE на весь пакет, поэтому id запоминаем. */
    private val downloadReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            if (intent.action != DownloadManager.ACTION_DOWNLOAD_COMPLETE) return
            val id = intent.getLongExtra(DownloadManager.EXTRA_DOWNLOAD_ID, -1)
            if (id <= 0 || id != prefs.getLong(KEY_DOWNLOAD, -1)) return
            verifyInstaller(id)
        }
    }
    private var receiverRegistered = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)

        nickInput = findViewById(R.id.nickInput)
        nickHint = findViewById(R.id.nickHint)
        addressText = findViewById(R.id.addressText)
        statusText = findViewById(R.id.serverStatus)
        ru = findViewById(R.id.radioRu)
        world = findViewById(R.id.radioWorld)
        copyAddress = findViewById(R.id.copyAddress)
        checkServer = findViewById(R.id.checkServer)

        nickInput.setText(prefs.getString(KEY_NICK, ""))
        if (prefs.getString(KEY_REGION, "ru") == "world") {
            world.isChecked = true
        } else {
            ru.isChecked = true
        }
        updateAddress()
        validateNick()

        nickInput.addTextChangedListener(object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) = Unit
            override fun onTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) = Unit
            override fun afterTextChanged(s: Editable?) {
                prefs.edit().putString(KEY_NICK, s?.toString()?.trim().orEmpty()).apply()
                validateNick()
            }
        })

        ru.setOnCheckedChangeListener { _, checked -> if (checked) selectRegion("ru") }
        world.setOnCheckedChangeListener { _, checked -> if (checked) selectRegion("world") }

        copyAddress.setOnClickListener {
            copy(selectedAddress(), getString(R.string.copied_address))
        }
        findViewById<Button>(R.id.copyNick).setOnClickListener {
            copy(nickInput.text.toString().trim(), getString(R.string.copied_nick))
        }
        checkServer.setOnClickListener { runCheck() }
        findViewById<Button>(R.id.downloadNeoforge).setOnClickListener { startInstallerDownload() }
        findViewById<Button>(R.id.installPojav).setOnClickListener { openUrl(POJAV_URL) }
        findViewById<Button>(R.id.openPojav).setOnClickListener { openPojav() }
        findViewById<TextView>(R.id.millidaLink).setOnClickListener {
            copy(selectedAddress(), getString(R.string.copied_address))
            openUrl(MILLIDA_URL)
        }
    }

    override fun onStart() {
        super.onStart()
        ContextCompat.registerReceiver(this, downloadReceiver,
            IntentFilter(DownloadManager.ACTION_DOWNLOAD_COMPLETE),
            ContextCompat.RECEIVER_NOT_EXPORTED)
        receiverRegistered = true
    }

    override fun onStop() {
        if (receiverRegistered) {
            unregisterReceiver(downloadReceiver)
            receiverRegistered = false
        }
        super.onStop()
    }

    private fun selectedAddress(): String = if (world.isChecked) ADDRESS_WORLD else ADDRESS_RU

    private fun selectRegion(region: String) {
        prefs.edit().putString(KEY_REGION, region).apply()
        updateAddress()
        statusText.text = getString(R.string.status_idle)
    }

    private fun updateAddress() {
        addressText.text = selectedAddress()
    }

    private fun validateNick() {
        val ok = NICK.matches(nickInput.text.toString().trim())
        nickHint.text = if (ok || nickInput.text.isNullOrEmpty()) {
            getString(R.string.nick_hint)
        } else {
            getString(R.string.nick_invalid)
        }
        nickHint.setTextColor(ContextCompat.getColor(this,
            if (ok || nickInput.text.isNullOrEmpty()) R.color.textSecondary else R.color.error))
    }

    private fun copy(value: String, message: String) {
        if (value.isEmpty()) return
        val clipboard = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        clipboard.setPrimaryClip(ClipData.newPlainText("Homecraft", value))
        Toast.makeText(this, message, Toast.LENGTH_SHORT).show()
    }

    private fun openUrl(url: String) {
        try {
            startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
        } catch (e: Exception) {
            Toast.makeText(this, getString(R.string.no_browser), Toast.LENGTH_LONG).show()
        }
    }

    private fun openPojav() {
        val intent = packageManager.getLaunchIntentForPackage(POJAV_PACKAGE)
        if (intent == null) {
            Toast.makeText(this, getString(R.string.pojav_missing), Toast.LENGTH_LONG).show()
            openUrl(POJAV_URL)
            return
        }
        startActivity(intent)
    }

    /** Проверка в фоне: сеть нельзя трогать в главном потоке. */
    private fun runCheck() {
        val address = selectedAddress()
        checkServer.isEnabled = false
        statusText.text = getString(R.string.status_checking)
        Thread {
            val result = ServerPing.check(address)
            runOnUiThread {
                checkServer.isEnabled = true
                statusText.text = if (result.reachable) {
                    getString(R.string.status_online, result.online, result.max,
                        result.version.ifEmpty { "?" }, result.host, result.port)
                } else {
                    getString(R.string.status_offline, result.error)
                }
            }
        }.start()
    }

    private fun startInstallerDownload() {
        if (Build.VERSION.SDK_INT <= Build.VERSION_CODES.P &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.WRITE_EXTERNAL_STORAGE) !=
            PackageManager.PERMISSION_GRANTED) {
            ActivityCompat.requestPermissions(this,
                arrayOf(Manifest.permission.WRITE_EXTERNAL_STORAGE), REQUEST_WRITE)
            return
        }
        enqueueInstaller()
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<out String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == REQUEST_WRITE) {
            if (grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED) {
                enqueueInstaller()
            } else {
                Toast.makeText(this, getString(R.string.download_needs_permission), Toast.LENGTH_LONG).show()
            }
        }
    }

    private fun enqueueInstaller() {
        val manager = getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager
        val request = DownloadManager.Request(Uri.parse(NEOFORGE_URL))
            .setTitle(NEOFORGE_FILE)
            .setDescription(getString(R.string.download_description))
            .setMimeType("application/java-archive")
            .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
            .setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, NEOFORGE_FILE)
        val id = manager.enqueue(request)
        prefs.edit().putLong(KEY_DOWNLOAD, id).apply()
        Toast.makeText(this, getString(R.string.download_started, NEOFORGE_FILE), Toast.LENGTH_LONG).show()
    }

    /** Скачанный установщик проверяется по SHA-1: битый файл ломает установку NeoForge. */
    private fun verifyInstaller(id: Long) {
        val manager = getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager
        val uri = manager.getUriForDownloadedFile(id) ?: return
        val digest = runCatching {
            contentResolver.openInputStream(uri)?.use { stream ->
                val md = MessageDigest.getInstance("SHA-1")
                val buffer = ByteArray(64 * 1024)
                while (true) {
                    val read = stream.read(buffer)
                    if (read <= 0) break
                    md.update(buffer, 0, read)
                }
                md.digest().joinToString("") { "%02x".format(it) }
            }
        }.getOrNull()
        val message = if (digest == NEOFORGE_SHA1) {
            getString(R.string.download_verified)
        } else {
            getString(R.string.download_broken)
        }
        Toast.makeText(this, message, Toast.LENGTH_LONG).show()
    }
}
