package app.levidpi

import android.Manifest
import android.animation.LayoutTransition
import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.Settings
import android.text.SpannableString
import android.text.Spanned
import android.text.TextUtils
import android.text.style.ForegroundColorSpan
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.WindowInsets
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import mobile.Mobile

/** Tek ekran: aç/kapat düğmesi, durum ve bu oturumda açılan siteler. */
class MainActivity : Activity() {

    companion object {
        /** `--ez ac true` ile açılırsa tünel doğrudan başlatılır. */
        const val EXTRA_START = "ac"
        private const val REQ_VPN = 1
        private const val REQ_NOTIF = 2
        private const val REQ_PICK = 3
        private const val REQ_INSTALL_PERMISSION = 4

        /** Yeni sürümün anlatıldığı indirme sayfası. */
        private const val DOWNLOAD_PAGE = "https://omeraydin00.github.io/levi-dpi/#android"
        /** Uygulama öne geldiğinde GitHub'a en fazla bu aralıkla sorulur. */
        private const val CHECK_EVERY_MS = 10 * 60 * 1000L

        /** "Güncellemeyi denetle" düğmesinin durumları. */
        private const val CHECK_IDLE = 0
        private const val CHECK_BUSY = 1
        private const val CHECK_UP_TO_DATE = 2
        private const val CHECK_FAILED = 3

        /** GitHub'daki daha yeni sürümün etiketi; yoksa null. */
        @Volatile private var newTag: String? = null
        @Volatile private var checkedAt = 0L
        @Volatile private var checkState = CHECK_IDLE
    }

    private lateinit var power: PowerView
    private lateinit var status: TextView
    private lateinit var sub: TextView
    private lateinit var updateButton: TextView
    private lateinit var versionText: TextView
    private lateinit var checkText: TextView
    private lateinit var cardTitle: TextView
    private lateinit var cardCount: TextView
    private lateinit var cardBody: LinearLayout
    private lateinit var discordText: TextView
    private lateinit var discordNote: TextView
    private lateinit var discordPrimary: TextView
    private lateinit var discordSecondary: TextView

    private val medium: Typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
    private var cardKey: String? = null
    private var firstRender = true

    private val handler = Handler(Looper.getMainLooper())
    private val refresh = Runnable { render() }
    private val tick = object : Runnable {
        override fun run() {
            render()
            handler.postDelayed(this, 1000)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(buildView())
        power.setOnClickListener {
            if (Mobile.running()) TunnelService.stop(this) else requestStart()
            renderSoon()
        }
        // Ekran yeniden kurulurken (tema, döndürme) aynı isteği yineleme.
        if (savedInstanceState == null) intent?.let { handle(it) }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handle(intent)
    }

    private fun handle(intent: Intent) {
        if (intent.getBooleanExtra(EXTRA_START, false)) requestStart()
        // Bir Discord paketi "birlikte aç" ile doğrudan da verilebilir.
        val file = intent.data
        if (intent.action == Intent.ACTION_VIEW && file != null) {
            DiscordInstaller.start(this, file)
            renderSoon()
        }
    }

    override fun onResume() {
        super.onResume()
        handler.post(tick)
        checkForUpdate()
    }

    private fun currentVersion(): String? = try {
        packageManager.getPackageInfo(packageName, 0).versionName
    } catch (e: PackageManager.NameNotFoundException) {
        null
    }

    /**
     * Arka planda GitHub'a sorar; sonuç bir sonraki çizimde görünür.
     * manual ise (düğmeyle) sonuç birkaç saniye düğmenin yerinde yazar.
     */
    private fun checkForUpdate(manual: Boolean = false) {
        if (checkState == CHECK_BUSY) return
        val now = SystemClock.elapsedRealtime()
        if (!manual && checkedAt != 0L && now - checkedAt < CHECK_EVERY_MS) return
        val current = currentVersion() ?: return
        checkedAt = now
        if (manual) checkState = CHECK_BUSY
        Thread {
            val result = try {
                val tag = Mobile.newVersion(current)
                newTag = tag.ifEmpty { null }
                if (tag.isEmpty()) CHECK_UP_TO_DATE else CHECK_IDLE
            } catch (e: Exception) {
                // Sorulamadıysa önceden bulunan sürüm silinmez.
                CHECK_FAILED
            }
            if (manual) {
                checkState = result
                handler.postDelayed({ if (checkState == result) checkState = CHECK_IDLE }, 4000)
                renderSoon()
            }
        }.start()
    }

    override fun onPause() {
        handler.removeCallbacks(tick)
        handler.removeCallbacks(refresh)
        super.onPause()
    }

    private fun requestStart() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            // Bildirim izni olmadan da çalışır; yalnızca durum bildirimi görünmez.
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQ_NOTIF)
        }
        val consent = VpnService.prepare(this)
        if (consent != null) {
            @Suppress("DEPRECATION")
            startActivityForResult(consent, REQ_VPN)
        } else {
            TunnelService.start(this)
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == REQ_VPN && resultCode == RESULT_OK) {
            TunnelService.start(this)
            renderSoon()
        }
        if (requestCode == REQ_INSTALL_PERMISSION) {
            // Ayarlar sonuç kodu döndürmeyebilir; izne doğrudan bak.
            if (packageManager.canRequestPackageInstalls()) {
                pickDiscordFile()
            } else {
                DiscordInstaller.report(getString(R.string.discord_err_permission))
                renderSoon()
            }
        }
        val picked = data?.data
        if (requestCode == REQ_PICK && resultCode == RESULT_OK && picked != null) {
            DiscordInstaller.start(this, picked)
            renderSoon()
        }
    }

    /**
     * Sistemin dosya seçicisini açar; depolama izni gerekmez.
     *
     * Uygulama yükleme izni yoksa önce o istenir. Sistem bu izni kurulumun
     * ortasında da sorabiliyor, ama bazı telefonlarda izin verilip geri
     * dönülünce kurulumu iptal ediyor; o yüzden en başta alınır.
     */
    private fun pickDiscordFile() {
        if (!packageManager.canRequestPackageInstalls()) {
            val settings = Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:$packageName"))
            try {
                @Suppress("DEPRECATION")
                startActivityForResult(settings, REQ_INSTALL_PERMISSION)
                return
            } catch (e: ActivityNotFoundException) {
                // Ayar ekranı yoksa sistemin kendi sorusuna bırak.
            }
        }
        val pick = Intent(Intent.ACTION_OPEN_DOCUMENT)
            .addCategory(Intent.CATEGORY_OPENABLE)
            .setType("*/*")
        @Suppress("DEPRECATION")
        startActivityForResult(pick, REQ_PICK)
    }

    private fun open(intent: Intent?) {
        try {
            startActivity(intent ?: return)
        } catch (e: ActivityNotFoundException) {
            // Açacak uygulama yok; yapılacak bir şey de yok.
        }
    }

    private fun renderDiscord() {
        val version = DiscordInstaller.installedVersion(this)
        val progress = DiscordInstaller.progress
        val error = DiscordInstaller.error
        val abi = Build.SUPPORTED_ABIS.first()

        discordText.text = when {
            progress != null -> progress
            version != null -> getString(R.string.discord_installed, version)
            else -> getString(R.string.discord_missing)
        }
        discordNote.visibility = if (error != null || (version == null && progress == null)) View.VISIBLE else View.GONE
        discordNote.text = error ?: getString(R.string.discord_hint, abi)
        discordNote.setTextColor(getColor(if (error != null) R.color.error else R.color.text_secondary))

        val busy = progress != null
        // Kurulu değilken düğmeler adım sırasıyla durur: önce indir, sonra seç.
        discordPrimary.setText(if (version != null) R.string.discord_open else R.string.discord_download)
        discordSecondary.setText(if (version != null) R.string.discord_update else R.string.discord_pick)
        for (button in arrayOf(discordPrimary, discordSecondary)) {
            button.isEnabled = !busy
            button.alpha = if (busy) 0.45f else 1f
        }
        discordPrimary.setOnClickListener {
            if (version != null) open(packageManager.getLaunchIntentForPackage(DiscordInstaller.PACKAGE))
            else open(Intent(Intent.ACTION_VIEW, Uri.parse(DiscordInstaller.DOWNLOAD_URL)))
        }
        discordSecondary.setOnClickListener { pickDiscordFile() }
    }

    /** Servis açılıp kapanırken saniyelik yenilemeyi beklemeden ekranı günceller. */
    private fun renderSoon() {
        handler.postDelayed(refresh, 200)
        handler.postDelayed(refresh, 700)
    }

    private fun render() {
        val on = Mobile.running()
        power.setOn(on, animate = !firstRender)
        firstRender = false
        power.contentDescription = getString(if (on) R.string.turn_off else R.string.turn_on)
        status.setText(if (on) R.string.status_on else R.string.status_off)
        sub.text = if (on) connectedLine() else getString(R.string.tap_to_turn_on)
        val tag = newTag
        updateButton.visibility = if (tag != null) View.VISIBLE else View.GONE
        if (tag != null) updateButton.text = getString(R.string.update_download, tag)
        renderCheck(tag != null)

        val error = if (on) null else TunnelService.lastError
        val sites = if (on) {
            Mobile.opened().split('\n').map { it.trim() }.filter { it.isNotEmpty() }
        } else {
            emptyList()
        }
        val key = "$on|$error|$sites"
        if (key != cardKey) {
            cardKey = key
            fillCard(on, error, sites)
        }
        renderDiscord()
    }

    /** En alttaki sürüm satırı: yeni sürüm yokken denetleme düğmesi. */
    private fun renderCheck(hasUpdate: Boolean) {
        checkText.visibility = if (hasUpdate) View.GONE else View.VISIBLE
        val state = checkState
        checkText.setText(
            when (state) {
                CHECK_BUSY -> R.string.check_busy
                CHECK_UP_TO_DATE -> R.string.check_up_to_date
                CHECK_FAILED -> R.string.check_failed
                else -> R.string.check_update
            }
        )
        val clickable = state == CHECK_IDLE || state == CHECK_FAILED
        checkText.isClickable = clickable
        checkText.setTextColor(getColor(if (clickable) R.color.brand_blue else R.color.text_secondary))
    }

    /** Yeşil durum noktası, "Bağlı" ve her saniye ilerleyen süre. */
    private fun connectedLine(): CharSequence {
        val started = TunnelService.startedAt
        val seconds = if (started > 0) (SystemClock.elapsedRealtime() - started) / 1000 else 0
        val clock = if (seconds >= 3600) {
            "%d:%02d:%02d".format(seconds / 3600, seconds / 60 % 60, seconds % 60)
        } else {
            "%02d:%02d".format(seconds / 60, seconds % 60)
        }
        val text = SpannableString("●  " + getString(R.string.connected_for, clock))
        text.setSpan(ForegroundColorSpan(getColor(R.color.brand_teal)), 0, 1, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        return text
    }

    private fun fillCard(on: Boolean, error: String?, sites: List<String>) {
        cardBody.removeAllViews()
        cardTitle.setTextColor(getColor(if (error != null) R.color.error else R.color.text_secondary))
        cardCount.visibility = if (sites.isEmpty()) View.GONE else View.VISIBLE
        cardCount.text = sites.size.toString()
        when {
            error != null -> {
                cardTitle.setText(R.string.failed_title)
                cardBody.addView(paragraph(error, R.color.text))
            }
            !on -> {
                cardTitle.setText(R.string.how_title)
                for (id in intArrayOf(R.string.how_1, R.string.how_2, R.string.how_3)) {
                    cardBody.addView(bullet(getString(id)), rowParams())
                }
            }
            sites.isEmpty() -> {
                cardTitle.setText(R.string.opened_title)
                cardBody.addView(paragraph(getString(R.string.status_hint_on), R.color.text_secondary))
            }
            else -> {
                cardTitle.setText(R.string.opened_title)
                for (site in sites) cardBody.addView(siteRow(site), rowParams())
            }
        }
    }

    private fun rowParams() = LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply {
        topMargin = dp(14)
    }

    private fun paragraph(text: String, color: Int) = TextView(this).apply {
        this.text = text
        setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
        setTextColor(getColor(color))
        setLineSpacing(dp(3).toFloat(), 1f)
        setPadding(0, dp(12), 0, 0)
    }

    /** Renkli nokta + açıklama satırı. */
    private fun bullet(text: String): View {
        val dot = View(this).apply {
            background = GradientDrawable(
                GradientDrawable.Orientation.TL_BR,
                intArrayOf(getColor(R.color.brand_purple), getColor(R.color.brand_teal))
            ).apply { shape = GradientDrawable.OVAL }
        }
        val label = TextView(this).apply {
            this.text = text
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            setTextColor(getColor(R.color.text))
            setLineSpacing(dp(3).toFloat(), 1f)
        }
        return LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            addView(dot, LinearLayout.LayoutParams(dp(8), dp(8)).apply {
                topMargin = dp(6)
                marginEnd = dp(14)
            })
            addView(label, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
        }
    }

    /** Baş harfli yuvarlak rozet + site adı. */
    private fun siteRow(site: String): View {
        val blue = getColor(R.color.brand_blue)
        val badge = TextView(this).apply {
            text = site.take(1).uppercase()
            gravity = Gravity.CENTER
            typeface = medium
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            setTextColor(blue)
            background = GradientDrawable().apply {
                shape = GradientDrawable.OVAL
                setColor(Color.argb(36, Color.red(blue), Color.green(blue), Color.blue(blue)))
            }
        }
        val label = TextView(this).apply {
            text = site
            typeface = medium
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 16f)
            setTextColor(getColor(R.color.text))
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.MIDDLE
        }
        return LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(badge, LinearLayout.LayoutParams(dp(36), dp(36)).apply { marginEnd = dp(14) })
            addView(label, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
        }
    }

    /** Yuvarlak köşeli, ince çerçeveli boş kart. */
    private fun card() = LinearLayout(this).apply {
        orientation = LinearLayout.VERTICAL
        setPadding(dp(20), dp(18), dp(20), dp(20))
        background = GradientDrawable().apply {
            cornerRadius = dp(24).toFloat()
            setColor(getColor(R.color.surface))
            setStroke(dp(1), getColor(R.color.outline))
        }
    }

    /** Hap biçimli düğme: dolu olan marka geçişli, diğeri çerçeveli. */
    private fun pill(filled: Boolean) = TextView(this).apply {
        gravity = Gravity.CENTER
        typeface = medium
        setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
        maxLines = 1
        isClickable = true
        isFocusable = true
        val shape = if (filled) {
            setTextColor(Color.WHITE)
            GradientDrawable(
                GradientDrawable.Orientation.LEFT_RIGHT,
                intArrayOf(getColor(R.color.brand_purple), getColor(R.color.brand_blue), getColor(R.color.brand_teal))
            )
        } else {
            setTextColor(getColor(R.color.text))
            GradientDrawable().apply { setStroke(dp(1), getColor(R.color.outline)) }
        }
        shape.cornerRadius = dp(23).toFloat()
        // Dokununca dalga; maske düğmenin biçimiyle aynı.
        val mask = GradientDrawable().apply {
            cornerRadius = dp(23).toFloat()
            setColor(Color.WHITE)
        }
        background = RippleDrawable(ColorStateList.valueOf(0x33808080), shape, mask)
    }

    private fun dp(v: Int): Int =
        TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v.toFloat(), resources.displayMetrics).toInt()

    private fun buildView(): View {
        val column = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
        }

        // Üst başlık: işaret + ad.
        val header = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            setPadding(0, dp(20), 0, 0)
            addView(ImageView(context).apply {
                setImageResource(R.drawable.ic_stat)
                imageTintList = ColorStateList.valueOf(getColor(R.color.text))
            }, LinearLayout.LayoutParams(dp(22), dp(22)).apply { marginEnd = dp(8) })
            addView(TextView(context).apply {
                setText(R.string.app_name)
                typeface = medium
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 19f)
                setTextColor(getColor(R.color.text))
            })
        }

        power = PowerView(this)
        status = TextView(this).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 32f)
            typeface = Typeface.create("sans-serif", Typeface.BOLD)
            setTextColor(getColor(R.color.text))
            gravity = Gravity.CENTER
        }
        sub = TextView(this).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            setTextColor(getColor(R.color.text_secondary))
            gravity = Gravity.CENTER
            fontFeatureSettings = "tnum"
        }

        updateButton = pill(filled = true).apply {
            setPadding(dp(22), 0, dp(22), 0)
            visibility = View.GONE
            setOnClickListener { open(Intent(Intent.ACTION_VIEW, Uri.parse(DOWNLOAD_PAGE))) }
        }

        // Kart: kapalıyken kısa açıklama, açıkken açılan siteler.
        cardTitle = TextView(this).apply {
            typeface = medium
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            letterSpacing = 0.08f
        }
        cardCount = TextView(this).apply {
            typeface = medium
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            setTextColor(getColor(R.color.text_secondary))
            fontFeatureSettings = "tnum"
            visibility = View.GONE
        }
        val cardHeader = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            addView(cardTitle, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f))
            addView(cardCount)
        }
        cardBody = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
        }
        val card = card().apply {
            layoutTransition = LayoutTransition().apply { enableTransitionType(LayoutTransition.CHANGING) }
            addView(cardHeader, MATCH_PARENT, WRAP_CONTENT)
            addView(cardBody, MATCH_PARENT, WRAP_CONTENT)
        }

        // Discord kartı: kurulu değilse indirilen dosyadan kurar.
        discordText = TextView(this).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            setTextColor(getColor(R.color.text))
            setLineSpacing(dp(3).toFloat(), 1f)
        }
        discordNote = TextView(this).apply {
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
            setLineSpacing(dp(2).toFloat(), 1f)
        }
        discordPrimary = pill(filled = true)
        discordSecondary = pill(filled = false)
        val discordButtons = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            addView(discordPrimary, LinearLayout.LayoutParams(0, dp(46), 1f).apply { marginEnd = dp(10) })
            addView(discordSecondary, LinearLayout.LayoutParams(0, dp(46), 1f))
        }
        val discordCard = card().apply {
            addView(TextView(context).apply {
                setText(R.string.discord_title)
                typeface = medium
                setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
                letterSpacing = 0.08f
                setTextColor(getColor(R.color.text_secondary))
            })
            addView(discordText, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply { topMargin = dp(12) })
            addView(discordNote, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply { topMargin = dp(8) })
            addView(discordButtons, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply { topMargin = dp(16) })
        }

        column.addView(header, MATCH_PARENT, WRAP_CONTENT)
        column.addView(power, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply { topMargin = dp(4) })
        column.addView(status, MATCH_PARENT, WRAP_CONTENT)
        column.addView(sub, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply { topMargin = dp(6) })
        column.addView(updateButton, LinearLayout.LayoutParams(WRAP_CONTENT, dp(42)).apply { topMargin = dp(18) })
        column.addView(card, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply {
            topMargin = dp(32)
            marginStart = dp(20)
            marginEnd = dp(20)
        })
        column.addView(discordCard, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply {
            topMargin = dp(14)
            marginStart = dp(20)
            marginEnd = dp(20)
        })

        // En altta sürüm ve "Güncellemeyi denetle".
        versionText = TextView(this).apply {
            text = currentVersion()?.let { "v$it" } ?: ""
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
            setTextColor(getColor(R.color.text_secondary))
            fontFeatureSettings = "tnum"
        }
        checkText = TextView(this).apply {
            typeface = medium
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f)
            setPadding(dp(10), dp(10), dp(10), dp(10))
            setOnClickListener {
                checkForUpdate(manual = true)
                renderSoon()
            }
        }
        val versionRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            addView(versionText)
            addView(checkText)
        }
        column.addView(versionRow, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply { topMargin = dp(10) })

        val scroll = ScrollView(this).apply {
            isFillViewport = true
            isVerticalScrollBarEnabled = false
            addView(column, MATCH_PARENT, WRAP_CONTENT)
        }
        edgeToEdge(scroll, column)
        return scroll
    }

    /**
     * Pencere sistem çubuklarının altına kadar uzanır ama kaydırılan içerik
     * çubukların arasında kesilir: çubukların arkasında yalnızca düz zemin
     * rengi kalır, içerik saydam çubuğun altından görünmez.
     */
    private fun edgeToEdge(root: View, column: View) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            window.setDecorFitsSystemWindows(false)
            @Suppress("DEPRECATION")
            window.statusBarColor = Color.TRANSPARENT
            @Suppress("DEPRECATION")
            window.navigationBarColor = Color.TRANSPARENT
        }
        column.setPadding(0, 0, 0, dp(24))
        root.setOnApplyWindowInsetsListener { _, insets ->
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                val bars = insets.getInsets(
                    WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout()
                )
                root.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            }
            insets
        }
    }
}
