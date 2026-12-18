package app.levidpi

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Build
import android.os.SystemClock
import android.service.quicksettings.TileService
import android.content.ComponentName
import android.util.Log
import mobile.Mobile

/**
 * Telefonun trafiğini yerel bir VPN arayüzüne alır ve Go çekirdeğine verir.
 * Trafik başka bir sunucuya gitmez; çekirdek her bağlantıyı doğrudan hedefe
 * kendisi açar.
 */
class TunnelService : VpnService() {

    companion object {
        const val ACTION_STOP = "app.levidpi.STOP"
        private const val TAG = "levi-dpi"
        private const val CHANNEL = "durum"
        private const val NOTIF_ID = 1

        // Tünelin içindeki adresler. Dışarıda bir karşılıkları yok.
        private const val ADDR4 = "10.111.222.1"
        private const val DNS4 = "10.111.222.2"
        private const val ADDR6 = "fd66:6465:6c67::1"
        private const val MTU = 1500

        @Volatile
        var lastError: String? = null
            private set

        /** Tünelin açıldığı an (elapsedRealtime); kapalıyken 0. */
        @Volatile
        var startedAt: Long = 0L
            private set

        fun start(context: Context) {
            context.startForegroundService(Intent(context, TunnelService::class.java))
        }

        fun stop(context: Context) {
            context.startService(
                Intent(context, TunnelService::class.java).setAction(ACTION_STOP)
            )
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            shutdown()
            return START_NOT_STICKY
        }
        startForegroundCompat()
        if (!Mobile.running()) {
            try {
                open()
                startedAt = SystemClock.elapsedRealtime()
                lastError = null
            } catch (e: Exception) {
                Log.e(TAG, "başlatılamadı", e)
                lastError = e.message ?: e.toString()
                shutdown()
                return START_NOT_STICKY
            }
        }
        refreshTile()
        return START_STICKY
    }

    private fun open() {
        val builder = Builder()
            .setSession(getString(R.string.app_name))
            .setMtu(MTU)
            .addAddress(ADDR4, 24)
            .addRoute("0.0.0.0", 0)
            .addAddress(ADDR6, 64)
            .addRoute("::", 0)
            .addDnsServer(DNS4)
            // Çekirdeğin kendi bağlantıları tünele geri dönmesin.
            .addDisallowedApplication(packageName)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            builder.setMetered(false)
        }
        val pfd = builder.establish()
            ?: throw IllegalStateException("VPN izni verilmemiş")
        // Tanıtıcının sahipliği çekirdeğe geçer; kapatmayı o yapar.
        Mobile.start(pfd.detachFd().toLong(), MTU.toLong(), 0, { line -> Log.i(TAG, line) })
    }

    private fun shutdown() {
        Mobile.stop()
        startedAt = 0L
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
        refreshTile()
    }

    override fun onRevoke() {
        // Kullanıcı VPN'i sistem ayarlarından kapattı ya da başka bir VPN açtı.
        shutdown()
    }

    override fun onDestroy() {
        Mobile.stop()
        startedAt = 0L
        refreshTile()
        super.onDestroy()
    }

    private fun refreshTile() {
        TileService.requestListeningState(this, ComponentName(this, ToggleTile::class.java))
    }

    private fun startForegroundCompat() {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(
                CHANNEL,
                getString(R.string.notif_channel),
                NotificationManager.IMPORTANCE_LOW
            )
        )
        val open = PendingIntent.getActivity(
            this, 0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE
        )
        val notification: Notification = Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_stat)
            .setContentTitle(getString(R.string.app_name))
            .setContentText(getString(R.string.notif_text))
            .setContentIntent(open)
            .setOngoing(true)
            .build()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIF_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SYSTEM_EXEMPTED)
        } else {
            startForeground(NOTIF_ID, notification)
        }
    }
}
