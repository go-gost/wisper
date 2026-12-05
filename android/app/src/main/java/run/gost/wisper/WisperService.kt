package run.gost.wisper

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.VpnService
import android.os.Binder
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import androidx.core.content.ContextCompat
import org.json.JSONArray
import org.json.JSONObject
import java.io.BufferedReader
import java.io.File
import java.io.InputStreamReader
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.TimeUnit

/**
 * Hosts the Go backend in the foreground, and decides whether the app needs a
 * VPN device: a running device entrypoint — a tun or a tungo split, the two
 * types that own the device — is the only thing that wants one, so this
 * service polls for a running one and asks [TunVpnService] for the device (or
 * for its release).
 *
 * The device itself lives in that other service because only a *stopped*
 * VpnService clears a VPN — see the note there.
 */
class WisperService : Service() {

    companion object {
        private const val TAG = "WisperService"
        private const val CHANNEL_ID = "wisper_foreground"
        private const val NOTIFICATION_ID = 1
        private const val VPN_NOTIFICATION_ID = 2
        private const val POLL_INTERVAL_MS = 2000L
        // This cadence only buys anything while the rate text can be read: with
        // the screen off the notification is not visible, and with battery saver
        // on the system is asking for less. The VPN decision tolerates both —
        // arming and the screen-on kick poll immediately.
        private const val POWER_SAVE_POLL_INTERVAL_MS = 10_000L
        private const val SCREEN_OFF_POLL_INTERVAL_MS = 15_000L
        // How long an armed (but unclaimed) device is held before it expires:
        // longer than the UI's own 20s arm wait, so a start that is in flight
        // is never cut off, short enough that an abandoned arm releases.
        private const val ARM_TTL_MS = 60_000L
        private const val BACKEND_URL = "http://127.0.0.1:8900"

        /**
         * The entrypoint types that own the VPN device: a full tun tunnel, and
         * the tungo split, which is a tun device whose flows the rules send
         * either through the tunnel or direct. Any other type (p2p, tun hub,
         * harness entrypoints) has no device and must never hold one up.
         */
        internal fun isDeviceHolderType(type: String): Boolean = type == "tun" || type == "tungo"
    }

    // ---------------------------------------------------------------
    // Stats polling (background thread to avoid NetworkOnMainThreadException)
    // ---------------------------------------------------------------
    private val pollThread = HandlerThread("StatsPoller").apply { start() }
    private val pollHandler = Handler(pollThread.looper)
    private val pollRunnable = object : Runnable {
        override fun run() {
            pollOnce()
            pollHandler.postDelayed(this, nextPollIntervalMs())
        }
    }

    /**
     * One poll tick: fetch the stats once and feed both users — the
     * notification's rate text and the VPN decision. `/api/stats` already
     * carries each entrypoint's status and options, so the old second request
     * to `/api/entrypoints` is gone.
     */
    private fun pollOnce() {
        val body = httpGet("/api/stats")
        if (body == null) {
            Log.w(TAG, "stats fetch failed, skipping tick")
            return
        }
        val stats = try {
            JSONObject(body)
        } catch (e: Exception) {
            Log.w(TAG, "stats parse failed, skipping tick", e)
            return
        }
        try {
            updateNotificationFrom(stats)
        } catch (e: Exception) {
            Log.w(TAG, "stats notification failed", e)
        }
        ensureVpn(stats)
    }

    /** Slower cadence when nothing can see the notification. */
    private fun nextPollIntervalMs(): Long = when {
        !isInteractive() -> SCREEN_OFF_POLL_INTERVAL_MS
        isPowerSaveMode() -> POWER_SAVE_POLL_INTERVAL_MS
        else -> POLL_INTERVAL_MS
    }

    private fun isInteractive(): Boolean =
        getSystemService(PowerManager::class.java)?.isInteractive ?: true

    private fun isPowerSaveMode(): Boolean =
        getSystemService(PowerManager::class.java)?.isPowerSaveMode == true

    // ---------------------------------------------------------------
    // Screen watch: refresh immediately when the notification becomes readable
    // ---------------------------------------------------------------
    private val screenReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            if (intent?.action == Intent.ACTION_SCREEN_ON) kickVpn()
        }
    }

    private fun startScreenWatch() {
        try {
            ContextCompat.registerReceiver(
                this,
                screenReceiver,
                IntentFilter(Intent.ACTION_SCREEN_ON),
                ContextCompat.RECEIVER_NOT_EXPORTED,
            )
        } catch (e: Exception) {
            Log.w(TAG, "register screen receiver failed", e)
        }
    }

    private fun stopScreenWatch() {
        try {
            unregisterReceiver(screenReceiver)
        } catch (e: Exception) {
            // Not registered: nothing to undo.
        }
    }

    // ---------------------------------------------------------------
    // VPN
    // ---------------------------------------------------------------
    /**
     * A tun device config the UI handed over before creating or updating its
     * entrypoint. The entrypoint cannot be created before its device exists, and
     * the device can only come from VpnService, so the form arms the VPN with
     * its own values. Dropped once the entrypoint carrying those values is
     * running: from then on the running entrypoint, not the form, decides
     * whether the VPN is needed.
     */
    @Volatile
    private var armedOptions: JSONObject? = null

    /** When [armedOptions] was set, so an arm nothing ever claims expires. */
    @Volatile
    private var armedAt = 0L

    /** Whether the foreground promotion for a VPN has already been done; the
     *  service type cannot be taken back, and asking for it twice is noise. */
    @Volatile
    private var vpnPromoted = false

    /**
     * Remembers the tun device config the UI is about to create, so the next
     * poll can bring the device up for it. Called from the web UI (through the
     * Activity's bridge) before it posts a tun or tungo entrypoint.
     */
    fun armVpn(net: String, routes: String, mtu: Int, dns: String) {
        armedOptions = JSONObject().apply {
            put("net", net)
            put("routes", routes)
            put("mtu", mtu)
            put("dns", dns)
        }
        armedAt = System.currentTimeMillis()
        kickVpn()
    }

    /** Runs a poll now instead of waiting for the next tick. */
    fun kickVpn() {
        pollHandler.post { pollOnce() }
    }

    /** Whether a device is up — what the UI waits for before creating its entrypoint. */
    fun vpnReady(): Boolean = VpnStatus.established

    /**
     * Brings the VPN up for the tun device the app is about to use — the armed
     * config, or an existing device entrypoint's (tun or tungo). A user who has
     * not permitted the VPN yet gets a nudge notification instead: establishing
     * needs consent, which only an Activity can ask for.
     *
     * Every failure here is logged, never thrown: this runs on the poll thread,
     * where an uncaught exception takes the whole service (and the backend with
     * it) down.
     */
    private fun ensureVpn(stats: JSONObject) {
        try {
            // A failed fetch already skipped the tick in pollOnce: treating an
            // unreachable backend as "nothing wants a device" released and
            // re-established the VPN around a running entrypoint — whose dup'd
            // fd then pointed at the destroyed interface while the system
            // routed new packets to the rebuilt one (2026-10-07真机直连黑洞).
            val running = findRunningDeviceEntrypoint(stats.optJSONArray("entrypoints"))
                ?.optJSONObject("options")

            // An arm that predates a takeover is stale: its device was taken
            // from under it, so re-establishing from it would race the app the
            // user switched to. A *newer* arm (the user starting an entrypoint)
            // is what the user wants and survives.
            if (armedOptions != null && VpnStatus.takenAt > armedAt) {
                armedOptions = null
            }

            // An arm nothing claims must not pin the device forever: the UI arms
            // and then starts the entrypoint within its own wait, so a longer
            // gap means the arm was abandoned (a form that armed but was never
            // saved, a start that failed).
            if (armedOptions != null && running == null &&
                System.currentTimeMillis() - armedAt > ARM_TTL_MS
            ) {
                armedOptions = null
            }

            val armed = armedOptions

            // The form's armed values exist to give an entrypoint that is about
            // to be created or updated its device. Once the entrypoint carrying
            // those values is running they are redundant — and they must not
            // outlive it, or a stopped entrypoint would keep the VPN up.
            if (running != null && armed != null && deviceOf(armed).config() == deviceOf(running).config()) {
                armedOptions = null
            }

            val opts = armedOptions ?: running
            if (opts == null) {
                // Nothing wants a device: neither a running tun or tungo
                // entrypoint nor an arm still waiting for one. Releasing is
                // what stops the VPN from outliving its reason — including
                // the system's idea of it, which only a stopped VpnService
                // clears.
                if (VpnStatus.established) {
                    Log.i(TAG, "no running device entrypoint: releasing the VPN device")
                    TunVpnService.release(this)
                }
                return
            }

            val device = deviceOf(opts)
            if (VpnStatus.established && VpnStatus.config == device.config()) {
                // The armed values stay while the device is up: they are what
                // holds it here until the entrypoint they were armed for is
                // running. Clearing them as soon as the device existed released
                // it on the next tick — before the UI's start reached the
                // backend — so a stopped tun entrypoint could not start at all.
                // They are cleared when the running entrypoint matches them, or
                // by the TTL above.
                // A device is up: a consent lost since (the user or another VPN
                // took it away) deserves a fresh nudge, not the old flag.
                vpnNudged = false
                promoteForegroundForVpn()
                return
            }

            // Consent belongs to the Activity (only it can show the dialog), so
            // a missing one is a nudge, not an attempt.
            if (VpnService.prepare(this) != null) {
                nudgeVpnPermission()
                return
            }

            if (VpnStatus.established) {
                // A changed config needs a new device; the old one goes away
                // with it, so a running entrypoint has to be started again.
                Log.i(TAG, "VPN config changed, re-establishing")
            }
            TunVpnService.ensure(this, device)
        } catch (e: Exception) {
            Log.w(TAG, "VPN poll failed", e)
        }
    }

    /**
     * The fields that define the device. The form's armed values and an
     * entrypoint's stored options describe the same device with different key
     * sets, so comparing whole JSON objects would call every swap between the
     * two a change and rebuild the device — which kills the copy the running
     * entrypoint holds.
     */
    private fun deviceOf(opts: JSONObject): VpnStatus.Device = VpnStatus.Device(
        net = opts.optString("net"),
        routes = opts.optString("routes"),
        mtu = opts.optInt("mtu"),
        dns = opts.optString("dns"),
    )

    /** The permission nudge is posted once, not on every poll. */
    private var vpnNudged = false

    /** The texts last posted, so an unchanged tick skips the notify call. */
    private var lastRateText: String? = null
    private var lastTotalText: String? = null

    // ---------------------------------------------------------------
    // Binder — exposes service state to bound activities
    // ---------------------------------------------------------------
    inner class LocalBinder : Binder() {
        val service: WisperService get() = this@WisperService
    }

    /** Volatile so the Activity can read it after binding. */
    @Volatile
    var isBackendReady: Boolean = false
        private set

    // ---------------------------------------------------------------
    // Lifecycle
    // ---------------------------------------------------------------
    override fun onCreate() {
        super.onCreate()
        Log.i(TAG, "onCreate")

        createNotificationChannel()

        // Development web mode: with WISPER_WEB_DIR set (adb shell setprop, or
        // `am start` with it exported), the Go backend serves the Lit UI from
        // that directory instead of the APK's embedded copy — so a web change
        // is `vite build` + `adb push` + reload, with no APK rebuild. Unset in
        // every release build, where the embedded copy is the only source. Read
        // through System.getenv so it works for a release-signed debug APK too.
        System.getenv("WISPER_WEB_DIR")?.let { dir ->
            if (File(dir).isDirectory) {
                Log.i(TAG, "web dev mode: serving $dir")
            } else {
                Log.w(TAG, "web dev mode: WISPER_WEB_DIR=$dir is not a directory, ignoring")
            }
        }

        // Start Go backend. The listen() call happens synchronously inside
        // wisperStartGo, so by the time it returns the port is open.
        val err = WisperJNI.start(filesDir.absolutePath, "127.0.0.1:8900")
        if (err != 0) {
            Log.e(TAG, "wisper start failed: $err")
            stopSelf()
            return
        }
        isBackendReady = true

        try {
            val notification = buildNotification(
                getString(R.string.app_name),
                getString(R.string.notification_running)
            )
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                startForeground(
                    NOTIFICATION_ID, notification,
                    android.content.pm.ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
                )
            } else {
                startForeground(NOTIFICATION_ID, notification)
            }
            Log.i(TAG, "startForeground succeeded")
        } catch (e: Exception) {
            Log.e(TAG, "startForeground failed", e)
        }

        startNetworkWatch()
        startScreenWatch()

        // Start periodic stats polling on background thread
        pollHandler.postDelayed(pollRunnable, POLL_INTERVAL_MS)
    }

    // ---------------------------------------------------------------
    // Default network watch
    // ---------------------------------------------------------------
    /**
     * Re-registers the relay when the phone's physical egress changes (Wi-Fi
     * <-> cellular). An existing socket stays bound to the network it was
     * created on, so without this the relay connection keeps writing into a
     * path that no longer routes while every status still reads connected.
     *
     * The callback is only a trigger. Its network is not usable as the answer:
     * once the app's own VPN is up the default callback reports `tun0`, and the
     * underlying physical switch does not change that name. A UDP connect probe
     * asks the kernel which source address this app's sockets actually get —
     * the app is excluded from its own VPN, so that is the physical path — and
     * only a changed address re-registers the relay.
     */
    private val networkThread = HandlerThread("NetworkWatch").apply { start() }
    private val networkHandler = Handler(networkThread.looper)
    private var networkCallback: ConnectivityManager.NetworkCallback? = null
    private var lastEgress: String? = null

    private fun startNetworkWatch() {
        val cm = getSystemService(ConnectivityManager::class.java) ?: return
        // The physical networks, not the VPN: this registration must survive
        // the VPN taking over the default path, so the switch underneath is
        // still visible.
        val req = NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
            .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .build()
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) = probeSoon()
            override fun onLost(network: Network) = probeSoon()
            override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) = probeSoon()
        }
        try {
            cm.registerNetworkCallback(req, cb)
            networkCallback = cb
            probeSoon()
        } catch (e: Exception) {
            Log.w(TAG, "registerNetworkCallback failed", e)
        }
    }

    /** Debounces a burst of network events into one probe after routing settles. */
    private fun probeSoon() {
        networkHandler.removeCallbacksAndMessages(null)
        networkHandler.postDelayed({ probeEgress() }, 500)
    }

    private fun probeEgress() {
        val addr = try {
            // connect() on UDP sends nothing; it only asks the kernel for the
            // route (and therefore the source address) a socket would use.
            java.net.DatagramSocket().use { s ->
                s.connect(java.net.InetAddress.getByName("1.1.1.1"), 53)
                s.localAddress?.hostAddress
            }
        } catch (e: Exception) {
            Log.w(TAG, "egress probe failed", e)
            return
        }
        if (addr == null) return
        val prev = lastEgress
        if (prev == null) {
            lastEgress = addr
            Log.i(TAG, "default network: egress=$addr")
            return
        }
        if (addr == prev) return
        lastEgress = addr
        val up = WisperJNI.networkChanged(addr)
        Log.i(TAG, "default network changed: $prev -> $addr (relay was up: $up)")
    }

    private fun stopNetworkWatch() {
        networkCallback?.let {
            try {
                getSystemService(ConnectivityManager::class.java)?.unregisterNetworkCallback(it)
            } catch (e: Exception) {
                Log.w(TAG, "unregisterNetworkCallback failed", e)
            }
        }
        networkCallback = null
        networkHandler.removeCallbacksAndMessages(null)
        networkThread.quitSafely()
    }

    override fun onBind(intent: Intent?): IBinder = LocalBinder()

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        Log.i(TAG, "onDestroy")
        stopNetworkWatch()
        stopScreenWatch()
        pollHandler.removeCallbacks(pollRunnable)
        pollThread.quitSafely()
        // The backend is stopping, so nothing will read the device again: the
        // release is named here, or a stopped backend would read like a revoke.
        Log.i(TUNFD_TAG, "release: WisperService.onDestroy fd=-1 (backend stopping)")
        WisperJNI.setTunFd(-1, "WisperService.onDestroy")
        WisperJNI.stop()
        super.onDestroy()
    }

    // ---------------------------------------------------------------
    // Notification
    // ---------------------------------------------------------------
    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(
                CHANNEL_ID,
                getString(R.string.notification_channel_name),
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = getString(R.string.notification_channel_description)
                setShowBadge(false)
                setSound(null, null)
                enableVibration(false)
            }
            val nm = getSystemService(NotificationManager::class.java)
            nm.createNotificationChannel(channel)
            Log.i(TAG, "Notification channel created: importance=${channel.importance}")
        }
    }

    private fun buildNotification(rateText: String, totalText: String): Notification {
        val launchIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_NEW_TASK
        }
        val launchPendingIntent = PendingIntent.getActivity(
            this, 0, launchIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        return Notification.Builder(this, CHANNEL_ID)
            .setContentTitle(rateText)
            .setContentText(totalText)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentIntent(launchPendingIntent)
            .setOngoing(true)
            .setCategory(Notification.CATEGORY_SERVICE)
            .setColor(getColor(android.R.color.holo_blue_dark))
            .build()
    }

    private fun updateNotification(rateText: String, totalText: String) {
        // Idle ticks produce the same text: skip the system-UI call entirely
        // rather than re-posting an unchanged notification every two seconds.
        if (rateText == lastRateText && totalText == lastTotalText) return
        lastRateText = rateText
        lastTotalText = totalText
        val nm = getSystemService(NotificationManager::class.java)
        nm.notify(NOTIFICATION_ID, buildNotification(rateText, totalText))
    }

    // ---------------------------------------------------------------
    // Stats fetching
    // ---------------------------------------------------------------
    private fun updateNotificationFrom(stats: JSONObject) {
        // A screen-off notification is not readable; the screen-on kick polls
        // immediately, so skip the work (and the system-UI call) until then.
        if (!isInteractive()) return

        val (totalInRate, totalOutRate) = sumRates(stats.optJSONArray("tunnels"))
        val (epInRate, epOutRate) = sumRates(stats.optJSONArray("entrypoints"))
        val (totalInBytes, totalOutBytes) = sumBytes(stats.optJSONArray("tunnels"))
        val (epInBytes, epOutBytes) = sumBytes(stats.optJSONArray("entrypoints"))

        val combinedInRate = totalInRate + epInRate
        val combinedOutRate = totalOutRate + epOutRate
        val combinedInBytes = totalInBytes + epInBytes
        val combinedOutBytes = totalOutBytes + epOutBytes

        val rateText = String.format(
            "↑ %s/s  ↓ %s/s",
            formatBytes(combinedInRate),
            formatBytes(combinedOutRate)
        )
        val totalText = String.format(
            "↑ %s  ↓ %s",
            formatBytes(combinedInBytes),
            formatBytes(combinedOutBytes)
        )

        updateNotification(rateText, totalText)
    }

    /** GETs a backend path, or null when the backend is not answering. */
    private fun httpGet(path: String): String? {
        return try {
            val conn = URL("$BACKEND_URL$path").openConnection() as HttpURLConnection
            conn.connectTimeout = 1500
            conn.readTimeout = 1500
            conn.requestMethod = "GET"
            conn.setRequestProperty("Accept", "application/json")

            val code = conn.responseCode
            if (code != 200) {
                Log.w(TAG, "$path HTTP $code")
                return null
            }

            BufferedReader(InputStreamReader(conn.inputStream)).use { it.readText() }
        } catch (e: Exception) {
            Log.w(TAG, "$path failed", e)
            null
        }
    }

    // ---------------------------------------------------------------
    // VPN establishment
    // ---------------------------------------------------------------

    /** The first *running* device entrypoint (tun or tungo) in a /api/stats
     *  "entrypoints" array, if any: the VPN exists to serve one, so a stopped
     *  or failed entrypoint — or one of a type that has no device — must not
     *  hold it up. A restored entrypoint counts as running from the moment it
     *  is listed: it is waiting for this app's device, not the other way
     *  round. */
    internal fun findRunningDeviceEntrypoint(entrypoints: JSONArray?): JSONObject? {
        if (entrypoints == null) return null
        for (i in 0 until entrypoints.length()) {
            val ep = entrypoints.optJSONObject(i) ?: continue
            if (isDeviceHolderType(ep.optString("type")) && ep.optString("status") == "running") return ep
        }
        return null
    }

    /**
     * Android 14 requires the "systemExempted" foreground service type for a
     * VPN, and only accepts it once the app is one, so the type follows the
     * VPN. The type cannot be taken back, so one promotion per process is
     * enough — and a second one would only repeat the notification.
     */
    private fun promoteForegroundForVpn() {
        if (vpnPromoted) return
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.UPSIDE_DOWN_CAKE) return
        vpnPromoted = true
        // The promotion posts its own text; forget what was posted before so
        // the next tick repaints the rates even if they are unchanged.
        lastRateText = null
        lastTotalText = null
        try {
            startForeground(
                NOTIFICATION_ID,
                buildNotification(
                    getString(R.string.app_name),
                    getString(R.string.notification_running)
                ),
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC or
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_SYSTEM_EXEMPTED
            )
        } catch (e: Exception) {
            Log.e(TAG, "startForeground (VPN) failed", e)
        }
    }

    /** Asks the user for the VPN permission (tapping runs the system dialog). */
    private fun nudgeVpnPermission() {
        if (vpnNudged) return
        val prepare = VpnService.prepare(this) ?: return
        vpnNudged = true

        val pendingIntent = PendingIntent.getActivity(
            this, 0, prepare,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val notification = Notification.Builder(this, CHANNEL_ID)
            .setContentTitle(getString(R.string.vpn_permission_title))
            .setContentText(getString(R.string.vpn_permission_text))
            .setSmallIcon(R.drawable.ic_notification)
            .setContentIntent(pendingIntent)
            .setAutoCancel(true)
            .build()

        getSystemService(NotificationManager::class.java)
            .notify(VPN_NOTIFICATION_ID, notification)
    }

    private fun sumRates(arr: org.json.JSONArray?): Pair<Long, Long> {
        if (arr == null) return Pair(0L, 0L)
        var inRate = 0L
        var outRate = 0L
        for (i in 0 until arr.length()) {
            val stats = arr.getJSONObject(i).optJSONObject("stats") ?: continue
            inRate += stats.optLong("input_rate_bytes", 0)
            outRate += stats.optLong("output_rate_bytes", 0)
        }
        return Pair(inRate, outRate)
    }

    private fun sumBytes(arr: org.json.JSONArray?): Pair<Long, Long> {
        if (arr == null) return Pair(0L, 0L)
        var inBytes = 0L
        var outBytes = 0L
        for (i in 0 until arr.length()) {
            val stats = arr.getJSONObject(i).optJSONObject("stats") ?: continue
            inBytes += stats.optLong("input_bytes", 0)
            outBytes += stats.optLong("output_bytes", 0)
        }
        return Pair(inBytes, outBytes)
    }

    // ---------------------------------------------------------------
    // Formatting
    // ---------------------------------------------------------------
    private fun formatBytes(bytes: Long): String {
        if (bytes < 1024) return "$bytes B"
        val units = arrayOf("KB", "MB", "GB", "TB")
        var value = bytes.toDouble()
        var unitIdx = -1
        while (value >= 1024.0 && unitIdx < units.size - 1) {
            value /= 1024.0
            unitIdx++
        }
        return if (unitIdx < 0) {
            "$bytes B"
        } else if (value >= 100.0) {
            String.format("%.0f %s", value, units[unitIdx])
        } else if (value >= 10.0) {
            String.format("%.1f %s", value, units[unitIdx])
        } else {
            String.format("%.2f %s", value, units[unitIdx])
        }
    }
}
