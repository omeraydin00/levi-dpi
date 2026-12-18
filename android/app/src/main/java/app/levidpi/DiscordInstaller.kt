package app.levidpi

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.content.pm.Signature
import android.net.Uri
import android.os.Build
import android.os.LocaleList
import android.util.Log
import java.io.File
import java.io.OutputStream
import java.security.MessageDigest

/**
 * Discord Türkiye'de Play Store'da olmadığı için elle indirilen paket
 * dosyasını (.apkm, .xapk, .apks) kurar. Bu dosyalar bir zip'tir: ana APK
 * ile işlemci, ekran ve dil parçaları. Android bunları dokununca kurmaz;
 * burada telefona uyanlar seçilip tek oturumda sistemin yükleyicisine
 * verilir.
 *
 * Parçalar olduğu gibi kurulur, yani Discord'un imzası korunur. Kurmadan
 * önce ana APK'nın imzası Discord'un yayımladığı parmak iziyle
 * karşılaştırılır; tutmuyorsa dosya reddedilir.
 */
object DiscordInstaller {

    const val PACKAGE = "com.discord"
    const val DOWNLOAD_URL = "https://www.apkmirror.com/?post_type=app_release&searchtype=apk&s=discord"

    private const val TAG = "levi-dpi"

    // https://discord.com/.well-known/assetlinks.json içindeki değerler.
    private val FINGERPRINTS = setOf(
        "3c39d23cf9367849a5c699395647fe0e5bfea5a1f1f40d8c717ddc70f8bfa113",
        "9903caadd39cb40b6a3ecb33c42cb885651dc4a8eaae27cc66569de86bddfc62",
    )

    private val ABIS = setOf("arm64_v8a", "armeabi_v7a", "armeabi", "x86", "x86_64")

    // Küçükten büyüğe ekran yoğunluğu kovaları.
    private val DENSITIES = listOf(
        "ldpi" to 120, "mdpi" to 160, "tvdpi" to 213, "hdpi" to 240,
        "xhdpi" to 320, "xxhdpi" to 480, "xxxhdpi" to 640,
    )

    /** Kurulum sürerken ekranda gösterilecek satır; boştayken null. */
    @Volatile
    var progress: String? = null
        private set

    /** Son denemenin hatası; yoksa null. */
    @Volatile
    var error: String? = null
        private set

    val busy: Boolean get() = progress != null

    /** Kurulu Discord'un sürümü; kurulu değilse null. */
    fun installedVersion(context: Context): String? = try {
        plain(context.packageManager.getPackageInfo(PACKAGE, 0).versionName)
    } catch (e: PackageManager.NameNotFoundException) {
        null
    }

    /** Discord sürüm adını "359.14 - Beta" diye yazar; ekranda "359.14 Beta" gösterilir. */
    private fun plain(version: String?): String = (version ?: "").replace(" - ", " ")

    /** Kurulum başlamadan çıkan bir engeli (ör. izin verilmedi) kartta gösterir. */
    fun report(message: String) {
        if (!busy) error = message
    }

    /** Seçilen dosyayı arka planda açar ve kurulumu başlatır. */
    fun start(context: Context, uri: Uri) {
        if (busy) return
        val app = context.applicationContext
        error = null
        progress = app.getString(R.string.discord_reading)
        Thread {
            try {
                install(app, uri)
            } catch (e: Refused) {
                clearCache(app)
                fail(e.message)
            } catch (e: Exception) {
                Log.e(TAG, "Discord kurulamadı", e)
                clearCache(app)
                fail(app.getString(R.string.discord_err_file))
            }
        }.start()
    }

    /** Sistem yükleyicisinden gelen sonucu işler. */
    fun onResult(context: Context, intent: Intent) {
        when (val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                // Onay penceresini kullanıcı görür ve kendisi onaylar.
                @Suppress("DEPRECATION")
                val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT) ?: return
                progress = context.getString(R.string.discord_confirm)
                context.startActivity(confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            }
            PackageInstaller.STATUS_SUCCESS -> {
                progress = null
                error = null
            }
            else -> {
                val detail = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)
                Log.w(TAG, "Discord kurulumu başarısız: $status $detail")
                val text = when (status) {
                    PackageInstaller.STATUS_FAILURE_ABORTED -> R.string.discord_err_aborted
                    PackageInstaller.STATUS_FAILURE_STORAGE -> R.string.discord_err_storage
                    PackageInstaller.STATUS_FAILURE_INCOMPATIBLE -> R.string.discord_err_incompatible
                    PackageInstaller.STATUS_FAILURE_CONFLICT -> R.string.discord_err_conflict
                    else -> R.string.discord_err_failed
                }
                fail(context.getString(text))
            }
        }
    }

    private class Refused(message: String) : Exception(message)

    /** Paketteki bir APK. Adı "base", "config.arm64_v8a", "krisp" gibidir. */
    private class Part(val entry: ZipArchive.Entry, val name: String)

    private fun fail(message: String?) {
        error = message
        progress = null
    }

    private fun install(context: Context, uri: Uri) {
        val temp = cacheDir(context)
        ZipArchive.open(context, uri, temp).use { zip ->
            val parts = zip.entries
                .filter { it.name.endsWith(".apk", ignoreCase = true) && !it.name.endsWith("/") }
                .map { Part(it, partName(it.name)) }
            val base = parts.firstOrNull { it.name == "base" }
                ?: throw Refused(context.getString(R.string.discord_err_file))
            val chosen = choose(context, parts.filter { it !== base })

            // Ana APK önce diske çıkar; imzası tutmuyorsa hiçbir şey kurulmaz.
            val baseFile = File(temp, "base.apk")
            zip.open(base.entry).use { input -> baseFile.outputStream().use { input.copyTo(it, 256 * 1024) } }
            val version = verify(context, baseFile)

            val total = baseFile.length() + chosen.sumOf { it.entry.size }
            var written = 0L
            fun copied(n: Int) {
                written += n
                progress = context.getString(
                    R.string.discord_copying, (written * 100 / maxOf(total, 1L)).toInt().coerceAtMost(100)
                )
            }

            val installer = context.packageManager.packageInstaller
            val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
            params.setAppPackageName(PACKAGE)
            params.setSize(total)
            val sessionId = installer.createSession(params)
            val session = installer.openSession(sessionId)
            try {
                session.openWrite("base.apk", 0, baseFile.length()).use { out ->
                    baseFile.inputStream().use { pump(it, out, ::copied) }
                    session.fsync(out)
                }
                for (part in chosen) {
                    session.openWrite(part.name + ".apk", 0, part.entry.size).use { out ->
                        zip.open(part.entry).use { pump(it, out, ::copied) }
                        session.fsync(out)
                    }
                }
                progress = context.getString(R.string.discord_installing, version)

                var flags = PendingIntent.FLAG_UPDATE_CURRENT
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) flags = flags or PendingIntent.FLAG_MUTABLE
                val result = PendingIntent.getBroadcast(
                    context, sessionId, Intent(context, DiscordInstallReceiver::class.java), flags
                )
                session.commit(result.intentSender)
                session.close()
            } catch (e: Exception) {
                session.abandon()
                throw e
            }
        }
        // Oturum kendi kopyasını tutuyor; geçici dosyalara gerek kalmadı.
        clearCache(context)
    }

    private fun pump(input: java.io.InputStream, out: OutputStream, copied: (Int) -> Unit) {
        val buffer = ByteArray(256 * 1024)
        while (true) {
            val n = input.read(buffer)
            if (n < 0) break
            out.write(buffer, 0, n)
            copied(n)
        }
    }

    /** Ana APK gerçekten Discord'un mu? Öyleyse sürüm adını döner. */
    private fun verify(context: Context, apk: File): String {
        val pm = context.packageManager
        val info: PackageInfo? = pm.getPackageArchiveInfo(apk.path, 0)
        if (info == null || info.packageName != PACKAGE) {
            throw Refused(context.getString(R.string.discord_err_not_discord))
        }
        var certs: Array<Signature>? = null
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            certs = pm.getPackageArchiveInfo(apk.path, PackageManager.GET_SIGNING_CERTIFICATES)
                ?.signingInfo?.apkContentsSigners
        }
        if (certs.isNullOrEmpty()) {
            // Bazı sürümler dosyadan okurken yeni alanı boş bırakır.
            @Suppress("DEPRECATION")
            certs = pm.getPackageArchiveInfo(apk.path, PackageManager.GET_SIGNATURES)?.signatures
        }
        val ok = !certs.isNullOrEmpty() && certs.all { cert ->
            val digest = MessageDigest.getInstance("SHA-256").digest(cert.toByteArray())
            digest.joinToString("") { "%02x".format(it) } in FINGERPRINTS
        }
        if (!ok) throw Refused(context.getString(R.string.discord_err_signature))
        return plain(info.versionName)
    }

    /**
     * Telefona uyan parçaları seçer. Parça adları "config.arm64_v8a",
     * "config.xxhdpi", "config.tr", "krisp", "krisp.config.arm64_v8a" gibidir.
     */
    private fun choose(context: Context, parts: List<Part>): List<Part> {
        fun qualifier(p: Part): String? = when {
            p.name.startsWith("config.") -> p.name.removePrefix("config.")
            ".config." in p.name -> p.name.substringAfter(".config.")
            else -> null // özellik modülü, her zaman kurulur
        }

        val qualifiers = parts.mapNotNull { qualifier(it) }.toSet()

        // İşlemci: telefonun desteklediklerinden dosyada olan ilki.
        val offered = qualifiers.filter { it in ABIS }
        val abi = Build.SUPPORTED_ABIS.map { it.replace('-', '_') }.firstOrNull { it in offered }
        if (offered.isNotEmpty() && abi == null) {
            throw Refused(
                context.getString(
                    R.string.discord_err_abi,
                    offered.joinToString(", ") { it.replace('_', '-') },
                    Build.SUPPORTED_ABIS.first()
                )
            )
        }

        // Ekran: telefonun yoğunluğunu karşılayan en küçük kova, yoksa en büyüğü.
        val dpi = context.resources.displayMetrics.densityDpi
        val buckets = DENSITIES.filter { it.first in qualifiers }
        val density = (buckets.firstOrNull { it.second >= dpi } ?: buckets.lastOrNull())?.first

        // Dil: telefonun dilleri ve yedek olarak İngilizce.
        val languages = HashSet<String>()
        languages.add("en")
        val locales = LocaleList.getDefault()
        for (i in 0 until locales.size()) {
            val code = locales[i].language
            languages.add(code)
            // Android eski kodları da kullanır.
            when (code) {
                "id" -> languages.add("in")
                "he" -> languages.add("iw")
                "yi" -> languages.add("ji")
            }
        }

        val densityNames = DENSITIES.map { it.first }.toSet() + "nodpi"
        return parts.filter { p ->
            val q = qualifier(p) ?: return@filter true
            when (q) {
                in ABIS -> q == abi
                in densityNames -> q == density
                else -> q.substringBefore('_').lowercase() in languages
            }
        }
    }

    /** "splits/split_config.arm64_v8a.apk" → "config.arm64_v8a"; ana APK → "base". */
    private fun partName(entry: String): String {
        val name = entry.substringAfterLast('/').removeSuffix(".apk").removeSuffix(".APK").removePrefix("split_")
        return if (name == "base" || name == PACKAGE || name == "base-master") "base" else name
    }

    private fun cacheDir(context: Context): File =
        File(context.cacheDir, "discord").apply { mkdirs() }

    private fun clearCache(context: Context) {
        File(context.cacheDir, "discord").deleteRecursively()
    }
}

/** Sistem yükleyicisinin sonucunu DiscordInstaller'a iletir. */
class DiscordInstallReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        DiscordInstaller.onResult(context, intent)
    }
}
