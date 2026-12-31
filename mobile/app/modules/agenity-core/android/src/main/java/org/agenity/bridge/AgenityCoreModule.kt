package org.agenity.bridge

import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.PowerManager
import android.provider.Settings
import android.util.Base64
import expo.modules.kotlin.Promise
import expo.modules.kotlin.exception.CodedException
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import java.util.Locale
import org.agenity.core.Core
import org.agenity.core.News
import org.agenity.core.Phone

/** What the Go code says about a no is a sentence for the person already. */
private class Said(why: Throwable) : CodedException("ERR_LINE", why.message ?: "This did not work.", null)

/** The door from the screens to mobile/core. */
class AgenityCoreModule : Module() {
  private var phone: Phone? = null
  private val context: Context get() = appContext.reactContext ?: throw Said(IllegalStateException("The app is not ready yet."))

  private inner class Ear : News {
    override fun state(state: String?, why: String?) = sendEvent("state", mapOf("state" to state, "why" to why))
    override fun event(kind: String?, data: String?) = sendEvent("news", mapOf("kind" to kind, "data" to data))
  }

  private val networks: ConnectivityManager? get() = appContext.reactContext?.getSystemService(ConnectivityManager::class.java)
  private fun online() = networks?.let { it.getNetworkCapabilities(it.activeNetwork)?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) } == true
  private val net = object : ConnectivityManager.NetworkCallback() {
    override fun onAvailable(network: Network) = sendEvent("net", mapOf("online" to true))
    override fun onLost(network: Network) = sendEvent("net", mapOf("online" to online()))
  }

  private inline fun <T> said(what: () -> T): T =
    try { what() } catch (why: Exception) { throw Said(why) }

  /** Has a thread of its own: what waits for the line must not hold up the others. */
  private fun apart(promise: Promise, what: () -> Any?) =
    Thread { try { promise.resolve(what()) } catch (why: Exception) { promise.reject(Said(why)) } }.start()

  override fun definition() = ModuleDefinition {
    Name("AgenityCore")
    Events("state", "news", "net")

    OnCreate { networks?.registerDefaultNetworkCallback(net) }
    Function("online") { online() }

    Function("isCode") { link: String -> Core.isCode(link) }
    // The engine of the screens knows no names of languages.
    Function("languageName") { code: String, inThe: String -> Locale.forLanguageTag(code).getDisplayName(Locale.forLanguageTag(inThe)) }
    AsyncFunction("connect") { link: String, name: String, promise: Promise -> apart(promise) { Core.connect(link, name) } }
    Function("giveUp") { Core.giveUp() }
    Function("open") { connection: String ->
      phone?.close()
      phone = said { Core.open(connection, Ear()) }
    }
    AsyncFunction("ask") { method: String, path: String, body: String, promise: Promise ->
      val now = phone ?: return@AsyncFunction promise.reject(Said(IllegalStateException("This phone is not connected.")))
      apart(promise) { now.ask(method, path, body).let { mapOf("status" to it.status.toInt(), "text" to it.text()) } }
    }
    AsyncFunction("picture") { path: String, promise: Promise ->
      val now = phone ?: return@AsyncFunction promise.reject(Said(IllegalStateException("This phone is not connected.")))
      apart(promise) { now.ask("GET", path, "").let { mapOf("status" to it.status.toInt(), "body" to Base64.encodeToString(it.body ?: ByteArray(0), Base64.NO_WRAP)) } }
    }
    AsyncFunction("sound") { path: String, kind: String, before: String, body: ByteArray, most: Int, promise: Promise ->
      val now = phone ?: return@AsyncFunction promise.reject(Said(IllegalStateException("This phone is not connected.")))
      apart(promise) { now.sound(path, kind, before, body, most.toLong()).let { mapOf("status" to it.status.toInt(), "body" to (it.body ?: ByteArray(0))) } }
    }
    Function("sleep") { newest: String -> phone?.sleep(); Closed.toBack(context, newest) }
    Function("wake") { Closed.toFront(context); phone?.wake() }
    // Messages while the app is closed, see Closed.kt.
    Function("tell") { connection: String, quiet: Boolean -> Closed.start(context, connection, quiet) }
    Function("tellNoMore") { Closed.stop(context) }
    // A phone that lies still for a while lets only these apps reach the internet.
    Function("askToStayAwake") {
      if (!context.getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(context.packageName))
        try { context.startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + context.packageName)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) } catch (_: Exception) { /* this phone has no such question */ }
    }
    Function("close") { phone?.close(); phone = null }
    OnDestroy { phone?.close(); phone = null; try { networks?.unregisterNetworkCallback(net) } catch (_: IllegalArgumentException) { /* it was never heard */ }; appContext.reactContext?.let { Closed.toBack(it, "") } }
  }
}
