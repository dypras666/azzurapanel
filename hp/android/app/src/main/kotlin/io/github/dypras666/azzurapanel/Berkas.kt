package io.github.dypras666.azzurapanel

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.ContentValues
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.DocumentsContract
import android.provider.MediaStore
import android.webkit.CookieManager
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Executors

// Memilih berkas untuk diunggah lewat halaman panel, dan menyimpan unduhan dari panel ke HP. WebView tidak mengerjakan
// keduanya sendiri. Unduhan tidak dititipkan ke DownloadManager, karena layanan itu tidak ikut ikatan Wi-Fi aplikasi ini,
// jadi panel di hotspot STB yang tanpa internet tidak bisa dijangkaunya.
class Berkas(private val layar: Activity, pengirim: BinaryMessenger) {
    private val pekerja = Executors.newSingleThreadExecutor() // satu per satu, supaya STB tidak kewalahan
    private var menungguPilihan: MethodChannel.Result? = null
    private val antreSimpan = ArrayDeque<Unduhan>() // Android 9 ke bawah: tempat simpannya ditanyakan satu per satu

    private class Unduhan(val alamat: String, val nama: String, val hasil: MethodChannel.Result)

    init {
        MethodChannel(pengirim, "azzurapanel/berkas").setMethodCallHandler { panggilan, hasil ->
            when (panggilan.method) {
                "pilih" -> pilih(panggilan, hasil)
                "unduh" -> unduh(Unduhan(panggilan.argument<String>("alamat")!!, panggilan.argument<String>("nama")!!, hasil))
                else -> hasil.notImplemented()
            }
        }
    }

    private fun pilih(panggilan: MethodCall, hasil: MethodChannel.Result) {
        menungguPilihan?.success(emptyList<String>())
        menungguPilihan = hasil
        val jenis = panggilan.argument<List<String>>("jenis").orEmpty()
        val niat = Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*")
            .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, panggilan.argument<Boolean>("banyak") == true)
        if (jenis.isNotEmpty()) niat.putExtra(Intent.EXTRA_MIME_TYPES, jenis.toTypedArray())
        try {
            layar.startActivityForResult(niat, KODE_PILIH)
        } catch (_: ActivityNotFoundException) {
            menungguPilihan = null
            hasil.error("pilih", "Tidak ada aplikasi untuk memilih berkas di HP ini", null)
        }
    }

    private fun unduh(u: Unduhan) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) return simpan(u, null)
        antreSimpan.addLast(u)
        if (antreSimpan.size == 1) tanyaTempat()
    }

    private fun tanyaTempat() {
        val u = antreSimpan.firstOrNull() ?: return
        val niat = Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
            .setType(JENIS_UMUM).putExtra(Intent.EXTRA_TITLE, u.nama)
        try {
            layar.startActivityForResult(niat, KODE_SIMPAN)
        } catch (_: ActivityNotFoundException) {
            antreSimpan.removeFirst()
            u.hasil.error("unduh", "Tidak ada aplikasi untuk menyimpan berkas di HP ini", null)
            tanyaTempat()
        }
    }

    /** Dipanggil MainActivity. Mengembalikan true kalau jawabannya memang untuk berkas ini. */
    fun jawaban(kode: Int, hasilKode: Int, data: Intent?): Boolean {
        val jadi = if (hasilKode == Activity.RESULT_OK) data else null
        when (kode) {
            KODE_PILIH -> {
                val klip = jadi?.clipData
                val daftar = if (klip != null) (0 until klip.itemCount).mapNotNull { klip.getItemAt(it).uri } else listOfNotNull(jadi?.data)
                // Hanya content://, supaya aplikasi lain tidak bisa menyodorkan berkas di dalam aplikasi ini sendiri.
                menungguPilihan?.success(daftar.filter { it.scheme == "content" }.map { it.toString() })
                menungguPilihan = null
            }
            KODE_SIMPAN -> {
                val u = antreSimpan.removeFirstOrNull() ?: return true
                val tujuan = jadi?.data
                if (tujuan == null) u.hasil.success(false) else simpan(u, tujuan)
                tanyaTempat()
            }
            else -> return false
        }
        return true
    }

    // tujuan kosong berarti folder Download, yang sejak Android 10 bisa ditulisi tanpa izin.
    private fun simpan(u: Unduhan, tujuan: Uri?) {
        val kue = CookieManager.getInstance().getCookie(u.alamat)
        pekerja.execute {
            val galat = try {
                ambil(u, kue, tujuan)
                null
            } catch (e: Exception) {
                e.message ?: "Sambungan ke STB terputus"
            }
            layar.runOnUiThread { if (galat == null) u.hasil.success(true) else u.hasil.error("unduh", galat, null) }
        }
    }

    private fun ambil(u: Unduhan, kue: String?, tujuan: Uri?) {
        val s = URL(u.alamat).openConnection() as HttpURLConnection
        s.connectTimeout = 10_000
        s.readTimeout = 60_000
        s.instanceFollowRedirects = false
        s.setRequestProperty("Accept-Encoding", "identity")
        if (kue != null) s.setRequestProperty("Cookie", kue)
        try {
            if (s.responseCode != 200) throw IOException("Panel menolak unduhan ini (kode ${s.responseCode})")
            val ke = tujuan ?: berkasDownload(u.nama)
            try {
                val panjang = s.contentLengthLong
                val tersalin = s.inputStream.use { dari ->
                    (layar.contentResolver.openOutputStream(ke) ?: throw IOException("Berkas tidak bisa ditulis")).use { dari.copyTo(it, 64 * 1024) }
                }
                if (panjang >= 0 && tersalin != panjang) throw IOException("Unduhan terputus sebelum selesai")
                if (tujuan == null) layar.contentResolver.update(ke, ContentValues().apply { put(MediaStore.MediaColumns.IS_PENDING, 0) }, null, null)
            } catch (e: Exception) {
                // Sisa berkas yang tidak utuh tidak ditinggal di HP.
                runCatching { if (tujuan == null) layar.contentResolver.delete(ke, null, null) else DocumentsContract.deleteDocument(layar.contentResolver, ke) }
                throw e
            }
        } finally {
            s.disconnect()
        }
    }

    private fun berkasDownload(nama: String): Uri {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) throw IOException("Tempat simpan belum dipilih")
        val isi = ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, nama)
            put(MediaStore.MediaColumns.MIME_TYPE, JENIS_UMUM) // jenis umum supaya Android tidak menambahi akhiran nama
            put(MediaStore.MediaColumns.IS_PENDING, 1)
        }
        return layar.contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, isi) ?: throw IOException("Folder Download tidak bisa ditulis")
    }

    fun tutup() = pekerja.shutdown()

    private companion object {
        const val KODE_PILIH = 4101
        const val KODE_SIMPAN = 4102
        const val JENIS_UMUM = "application/octet-stream"
    }
}
