package org.agenity.bridge

import android.app.AlarmManager
import android.app.KeyguardManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.RemoteInput
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.drawable.Icon
import android.net.ConnectivityManager
import android.net.Network
import android.net.Uri
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.os.SystemClock
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import android.util.Log
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import org.agenity.core.Core
import org.agenity.core.Note
import org.agenity.core.Notes
import org.agenity.core.Waiting

/*
 * Messages while the app is closed. No push service carries them: the phone waits at the hub for a
 * bell that says nothing, and then asks its Agenity itself (mobile/core/waiting.go). Android lets an
 * app wait only as long as the person sees that it does, so there is a quiet line among the notes.
 */

/** What is needed for it when the screens do not run, for example after the phone was off. */
internal object Closed {
  private const val PLACE = "agenity-closed"
  private const val CIPHER = "AES/GCM/NoPadding"

  /** The app is on the screen, and shows what is new itself. */
  @Volatile var front = false

  private fun kept(c: Context) = c.getSharedPreferences(PLACE, Context.MODE_PRIVATE)
  fun on(c: Context) = kept(c).contains("connection")
  fun quiet(c: Context) = kept(c).getBoolean("quiet", false)
  fun shown(c: Context): String = kept(c).getString("shown", "") ?: ""
  fun keep(c: Context, shown: String) = kept(c).edit().putString("shown", shown).apply()
  fun connection(c: Context): String? = kept(c).getString("connection", null)?.let { opened(it) }

  fun start(c: Context, connection: String, quiet: Boolean) {
    front = true // only the screens say it
    kept(c).edit().putString("connection", sealed(connection)).putBoolean("quiet", quiet).apply()
    ClosedService.now?.settle()
    c.startForegroundService(Intent(c, ClosedService::class.java))
  }

  fun stop(c: Context) {
    kept(c).edit().clear().apply()
    c.stopService(Intent(c, ClosedService::class.java))
    c.getSystemService(NotificationManager::class.java).cancelAll()
  }

  fun toFront(c: Context) {
    front = true
    ClosedService.now?.settle()
    if (on(c)) ClosedService.now?.sweep()
  }

  /** newest is when the newest message was written that the person has seen in the list. */
  fun toBack(c: Context, newest: String) {
    front = false
    if (!on(c)) return
    keep(c, Core.since(shown(c), newest))
    ClosedService.now?.settle()
  }

  // The connection is the key of this phone. It lies here as it does in the place of the app: only
  // the safe part of the phone can open it.
  private fun key(): SecretKey {
    val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
    (store.getKey(PLACE, null) as? SecretKey)?.let { return it }
    val how = KeyGenParameterSpec.Builder(PLACE, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
      .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build()
    return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").apply { init(how) }.generateKey()
  }

  private fun sealed(text: String): String {
    val by = Cipher.getInstance(CIPHER).apply { init(Cipher.ENCRYPT_MODE, key()) }
    return Base64.encodeToString(by.iv + by.doFinal(text.toByteArray()), Base64.NO_WRAP)
  }

  private fun opened(text: String): String? = try {
    val all = Base64.decode(text, Base64.NO_WRAP)
    val by = Cipher.getInstance(CIPHER).apply { init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, all, 0, 12)) }
    String(by.doFinal(all, 12, all.size - 12))
  } catch (why: Exception) {
    Log.w("Agenity", "what is needed to wait for messages cannot be read", why)
    null
  }
}

class ClosedService : Service(), Notes {
  private var waiting: Waiting? = null
  private lateinit var awake: PowerManager.WakeLock
  private val notes get() = getSystemService(NotificationManager::class.java)
  private val ways = object : ConnectivityManager.NetworkCallback() {
    override fun onAvailable(network: Network) { waiting?.nudge(true) }
  }

  override fun onBind(intent: Intent?): IBinder? = null

  override fun onCreate() {
    super.onCreate()
    notes.createNotificationChannel(NotificationChannel(MESSAGES, "Messages", NotificationManager.IMPORTANCE_HIGH).apply { description = "Questions for you, and answers that you wait for" })
    notes.createNotificationChannel(NotificationChannel(WAITS, "Waits for messages", NotificationManager.IMPORTANCE_MIN).apply { description = "Android shows this as long as the app hears of messages while it is closed. You can hide it."; setShowBadge(false) })
    awake = getSystemService(PowerManager::class.java).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "agenity:look").apply { setReferenceCounted(false) }
    now = this
    if (!holds()) return
    getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(ways)
    getSystemService(AlarmManager::class.java).setInexactRepeating(
      AlarmManager.ELAPSED_REALTIME_WAKEUP, SystemClock.elapsedRealtime() + AlarmManager.INTERVAL_FIFTEEN_MINUTES, AlarmManager.INTERVAL_FIFTEEN_MINUTES, ClosedReceiver.time(this))
  }

  /** Without the line among the notes Android ends the service after a moment. */
  private fun holds(): Boolean = try {
    val line = Notification.Builder(this, WAITS).setSmallIcon(R.drawable.agenity_note).setContentTitle("You hear of questions for you").setContentIntent(opens("home")).setOngoing(true).build()
    if (Build.VERSION.SDK_INT >= 34) startForeground(LINE, line, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE) else startForeground(LINE, line)
    true
  } catch (why: RuntimeException) { // Android does not let it begin now; ClosedReceiver tries it again
    Log.w("Agenity", "the phone does not let the app wait for messages now", why)
    stopSelf()
    false
  }

  override fun onStartCommand(intent: Intent?, flags: Int, id: Int): Int {
    if (!holds()) return START_NOT_STICKY
    settle()
    if (intent?.action == ANSWER) answer(intent)
    return START_STICKY
  }

  /** Waits exactly while the app is not on the screen. */
  @Synchronized fun settle() {
    if (Closed.front || !Closed.on(this)) {
      waiting?.close()
      waiting = null
      return
    }
    if (waiting != null) return
    val connection = Closed.connection(this) ?: return stopSelf()
    try { waiting = Core.listen(connection, Closed.shown(this), this) } catch (why: Exception) { Log.w("Agenity", why.message ?: "", why); stopSelf() }
  }

  /** The person looks at the app now, so the notes have done their work. */
  fun sweep() = notes.activeNotifications.filter { it.tag != null }.forEach { notes.cancel(it.tag, MESSAGE) }

  fun nudge() { waiting?.nudge(false) }

  override fun onDestroy() {
    now = null
    synchronized(this) { waiting?.close(); waiting = null }
    try { getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(ways) } catch (_: IllegalArgumentException) { /* it never began */ }
    if (!Closed.on(this)) getSystemService(AlarmManager::class.java).cancel(ClosedReceiver.time(this))
    if (awake.isHeld) awake.release()
    super.onDestroy()
  }

  // ---- What mobile/core says, from a thread of its own ----

  override fun works(on: Boolean) { if (on) awake.acquire(60_000) else if (awake.isHeld) awake.release() }
  override fun keep(shown: String?) = Closed.keep(this, shown ?: "")
  override fun read(place: String?) { place?.let { notes.cancel(it, MESSAGE) } }
  override fun counts(questions: Long) { waits = questions.toInt() }
  override fun say(note: Note?) { if (!Closed.front) show(note ?: return) }
  override fun over(why: String?) {
    Closed.stop(this)
    notes.notify(MESSAGE, Notification.Builder(this, MESSAGES).setSmallIcon(R.drawable.agenity_note).setContentTitle("Agenity").setContentText(why).setStyle(Notification.BigTextStyle().bigText(why)).setContentIntent(opens("home")).setAutoCancel(true).build())
  }

  // ---- The notes ----

  /** So many questions wait for the person: Android shows it at the icon, where the phone can. */
  @Volatile private var waits = 0

  /** page is what follows agenity:// */
  private fun opens(page: String): PendingIntent {
    val to = Intent(Intent.ACTION_VIEW, Uri.parse("agenity://$page")).setPackage(packageName)
    return PendingIntent.getActivity(this, 0, to, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
  }

  /** The address makes each one another: Android compares it, and not what lies in the extras. */
  private fun answers(note: Note, word: String): PendingIntent {
    val to = Intent(this, ClosedService::class.java).setAction(ANSWER).setData(Uri.Builder().scheme("agenity-note").authority(note.place).appendPath(note.question).appendPath(word).build())
      .putExtra("place", note.place).putExtra("title", note.title).putExtra("opens", note.opens).putExtra("chat", note.chat).putExtra("question", note.question).putExtra("word", word)
    val change = if (word == "" && Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else if (word == "") 0 else PendingIntent.FLAG_IMMUTABLE
    return PendingIntent.getForegroundService(this, 0, to, PendingIntent.FLAG_UPDATE_CURRENT or change)
  }

  private fun paper(title: String, text: String, page: String) = Notification.Builder(this, MESSAGES).setSmallIcon(R.drawable.agenity_note).setColor(0xffffd500.toInt())
    .setContentTitle(title).setContentText(text).setStyle(Notification.BigTextStyle().bigText(text)).setContentIntent(opens(page)).setAutoCancel(true)

  /** Without a sound, also when the person has wiped away the one before: a part of a group whose head would ring, and which has none. */
  private fun Notification.Builder.silent() = setOnlyAlertOnce(true).setGroup("silent").setGroupAlertBehavior(Notification.GROUP_ALERT_SUMMARY)

  private fun show(note: Note) {
    val quiet = Closed.quiet(this) // the app is locked, so a note does not show what is behind the lock
    val several = note.chat == "" // then its title says how many, and its text what
    val choices = note.choices.split('\n').filter { it != "" }
    val one = paper(note.title, if (quiet) (if (several) "Open the app to read them" else if (choices.isEmpty() && !note.inApp) "A new message" else "A question for you") else note.text, note.opens)
      .setCategory(Notification.CATEGORY_MESSAGE).setVisibility(Notification.VISIBILITY_PRIVATE).setNumber(waits)
    if (!note.rings) one.silent()
    if (note.inApp) one.addAction(Notification.Action.Builder(Icon.createWithResource(this, R.drawable.agenity_note), "Open", opens(note.opens)).build())
    else if (!quiet && !several) {
      val icon = Icon.createWithResource(this, R.drawable.agenity_note)
      // It counts as the word of the person, so nobody gives it who only finds the phone.
      fun does(name: String, word: String) = Notification.Action.Builder(icon, name, answers(note, word)).apply { if (Build.VERSION.SDK_INT >= 31) setAuthenticationRequired(true) }
      for (word in choices.take(BUTTONS)) one.addAction(does(word, word).build())
      // With own words, and with all the choices above the keyboard.
      one.addAction(does("Answer", "").addRemoteInput(RemoteInput.Builder("words").setLabel("Your answer").setChoices(choices.toTypedArray()).build()).build())
    }
    notes.notify(note.place, MESSAGE, one.build())
  }

  private fun answer(from: Intent) {
    fun of(what: String) = from.getStringExtra(what) ?: ""
    val place = of("place"); val title = of("title"); val opens = of("opens")
    val text = of("word").ifEmpty { RemoteInput.getResultsFromIntent(from)?.getCharSequence("words")?.toString()?.trim() ?: "" }
    if (text == "") return
    fun line(what: String, stays: Boolean) = notes.notify(place, MESSAGE, paper(title, what, opens).silent().apply { if (!stays) setTimeoutAfter(4_000) }.build())
    // Android 12 and later ask for the unlocking themselves.
    if (getSystemService(KeyguardManager::class.java).isDeviceLocked) return line("Not sent. Unlock the phone, and tap to answer in the app.", true)
    line("Sending: $text", true)
    Thread {
      try {
        val by = waiting ?: throw IllegalStateException("The app does not wait for messages now.")
        by.answer(of("chat"), of("question"), text)
        line("You: $text", false)
      } catch (why: Exception) {
        line("Not sent: “$text”. ${why.message ?: ""} Tap to answer in the app.", true)
      }
    }.start()
  }

  companion object {
    private const val MESSAGES = "messages"
    private const val WAITS = "waits"
    private const val ANSWER = "org.agenity.ANSWER"
    private const val BUTTONS = 2 // Android shows three, and the third one is for own words
    private const val LINE = 1
    private const val MESSAGE = 2

    /** The service while it runs. */
    @Volatile var now: ClosedService? = null
  }
}

/** The phone was switched on, the app is a new one, or a quarter of an hour is over. */
class ClosedReceiver : BroadcastReceiver() {
  override fun onReceive(context: Context, intent: Intent) {
    if (!Closed.on(context)) return
    ClosedService.now?.let { return it.nudge() }
    try {
      context.startForegroundService(Intent(context, ClosedService::class.java))
    } catch (why: IllegalStateException) {
      Log.w("Agenity", "the phone does not let the app wait for messages now", why)
    }
  }

  companion object {
    fun time(c: Context): PendingIntent = PendingIntent.getBroadcast(c, 0, Intent(c, ClosedReceiver::class.java).setAction("org.agenity.TIME"), PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
  }
}
