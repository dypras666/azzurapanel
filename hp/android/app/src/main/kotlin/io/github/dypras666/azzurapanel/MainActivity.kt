package io.github.dypras666.azzurapanel

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.Uri
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import java.net.Inet4Address

class MainActivity : FlutterActivity() {
    private var berkas: Berkas? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        berkas = Berkas(this, flutterEngine.dartExecutor.binaryMessenger)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "azzurapanel/jaringan").setMethodCallHandler { panggilan, hasil ->
            when (panggilan.method) {
                "ikat" -> hasil.success(ikat())
                "lepas" -> hasil.success(getSystemService(ConnectivityManager::class.java).bindProcessToNetwork(null))
                else -> hasil.notImplemented()
            }
        }
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "azzurapanel/tautan").setMethodCallHandler { panggilan, hasil ->
            if (panggilan.method == "buka") hasil.success(buka(panggilan.arguments as String)) else hasil.notImplemented()
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        if (berkas?.jawaban(requestCode, resultCode, data) != true) super.onActivityResult(requestCode, resultCode, data)
    }

    override fun onDestroy() {
        berkas?.tutup()
        super.onDestroy()
    }

    private fun buka(alamat: String): Boolean = try {
        startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(alamat)))
        true
    } catch (e: ActivityNotFoundException) {
        false
    }

    // Mengikat aplikasi ke Wi-Fi atau kabel, lalu mengembalikan alamat IPv4 HP di sana. Wi-Fi tanpa internet
    // (misalnya hotspot STB) tidak dipakai Android untuk sambungan biasa, jadi tanpa ikatan ini panel di sana
    // tidak bisa dijangkau. Kalau Wi-Fi tidak ada, ikatan dilepas.
    @Suppress("DEPRECATION")
    private fun ikat(): List<String> {
        val cm = getSystemService(ConnectivityManager::class.java)
        var pilihan: Network? = null
        val alamat = mutableListOf<String>()
        for (n in cm.allNetworks) {
            val k = cm.getNetworkCapabilities(n) ?: continue
            val l = cm.getLinkProperties(n) ?: continue
            val lokal = k.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) || k.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
            if (!lokal || k.hasTransport(NetworkCapabilities.TRANSPORT_VPN) || pilihan != null) continue
            for (a in l.linkAddresses) {
                val ip = a.address
                if (ip is Inet4Address) ip.hostAddress?.let { alamat.add(it) }
            }
            if (alamat.isNotEmpty()) pilihan = n
        }
        cm.bindProcessToNetwork(pilihan)
        return alamat
    }
}
