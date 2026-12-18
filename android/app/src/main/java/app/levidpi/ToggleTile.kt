package app.levidpi

import android.app.PendingIntent
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import mobile.Mobile

/** Hızlı ayarlar panelindeki aç/kapat kutucuğu. */
class ToggleTile : TileService() {

    override fun onStartListening() {
        render()
    }

    override fun onClick() {
        if (Mobile.running()) {
            TunnelService.stop(this)
            render(false)
            return
        }
        if (VpnService.prepare(this) == null) {
            TunnelService.start(this)
            render(true)
            return
        }
        // VPN izni henüz verilmemiş: izin penceresi için uygulamayı aç.
        val intent = Intent(this, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            .putExtra(MainActivity.EXTRA_START, true)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startActivityAndCollapse(
                PendingIntent.getActivity(
                    this, 0, intent,
                    PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
                )
            )
        } else {
            @Suppress("DEPRECATION", "StartActivityAndCollapseDeprecated")
            startActivityAndCollapse(intent)
        }
    }

    private fun render(on: Boolean = Mobile.running()) {
        val tile = qsTile ?: return
        tile.state = if (on) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.label = getString(R.string.app_name)
        tile.updateTile()
    }
}
