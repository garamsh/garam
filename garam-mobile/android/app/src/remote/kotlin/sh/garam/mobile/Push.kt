package sh.garam.mobile

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ContentProvider
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.database.Cursor
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.activity.result.ActivityResultLauncher
import androidx.activity.result.contract.ActivityResultContracts
import com.google.android.gms.tasks.Tasks
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.installations.FirebaseInstallations
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

// Waking this phone by Firebase Cloud Messaging (lib/devices/phone_push.dart).
// Firebase makes an installation ID and sends what it says about the phone
// once it is begun and asked for a token, so it is begun by `begin` alone,
// which only a phone whose owner allowed notifications reaches.
object Push {
    private const val PREFERENCES = "garam.push"

    // Firebase holds something of this phone, or may.
    private const val ON = "on"

    // A push that arrives is shown.
    private const val SHOWS = "shows"
    private const val MESSAGES = "messages"

    fun register(activity: FlutterFragmentActivity, engine: FlutterEngine) {
        MethodChannel(engine.dartExecutor.binaryMessenger, "sh.garam.mobile/push")
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "may" -> result.success(may(activity))
                    "prompts" -> result.success(prompts())
                    "ask" -> ask(activity, result)
                    "start" -> start(activity, result)
                    "stop" -> stop(activity, result)
                    "settings" -> {
                        openSettings(activity)
                        result.success(true)
                    }
                    "begun" -> result.success(FirebaseApp.getApps(activity).isNotEmpty())
                    else -> result.notImplemented()
                }
            }
    }

    // "never" in a build with no Firebase project; else what the phone's
    // settings say, of the app or of its one channel.
    private fun may(context: Context): String {
        if (BuildConfig.FIREBASE_APP_ID.isEmpty()) return "never"
        val manager = manager(context)
        val channel = manager.getNotificationChannel(MESSAGES)
        return if (manager.areNotificationsEnabled() &&
            channel?.importance != NotificationManager.IMPORTANCE_NONE
        ) {
            "allowed"
        } else {
            "off"
        }
    }

    // Before Android 13 notifications are shown unless turned off, and the
    // app asks instead.
    private fun prompts(): Boolean =
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU

    private fun openSettings(context: Context) {
        context.startActivity(
            Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                .putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName),
        )
    }

    private fun ask(activity: FlutterFragmentActivity, result: MethodChannel.Result) {
        if (!prompts() || may(activity) != "off") {
            result.success(may(activity) == "allowed")
            return
        }
        var asking: ActivityResultLauncher<String>? = null
        asking = activity.activityResultRegistry.register(
            "sh.garam.mobile.push",
            ActivityResultContracts.RequestPermission(),
        ) { allowed ->
            asking?.unregister()
            result.success(allowed)
        }
        asking.launch(Manifest.permission.POST_NOTIFICATIONS)
    }

    private fun start(context: Context, result: MethodChannel.Result) {
        if (may(context) != "allowed") {
            result.success(null)
            return
        }
        preferences(context).edit().putBoolean(ON, true).putBoolean(SHOWS, true).commit()
        begin(context)
        FirebaseMessaging.getInstance().token.addOnCompleteListener { token ->
            result.success(if (token.isSuccessful) token.result else null)
        }
    }

    // Deletes the token and the installation ID. Where Google is not
    // reached the phone stays on and the next call tries again.
    private fun stop(context: Context, result: MethodChannel.Result) {
        if (!preferences(context).getBoolean(ON, false)) {
            result.success(true)
            return
        }
        preferences(context).edit().putBoolean(SHOWS, false).commit()
        manager(context).cancelAll()
        begin(context)
        FirebaseMessaging.getInstance().deleteToken()
            .continueWithTask { deleted ->
                if (deleted.isSuccessful) {
                    FirebaseInstallations.getInstance().delete()
                } else {
                    Tasks.forException(deleted.exception!!)
                }
            }
            .addOnCompleteListener { gone ->
                if (gone.isSuccessful) {
                    preferences(context).edit().putBoolean(ON, false).commit()
                }
                result.success(gone.isSuccessful)
            }
    }

    // A process a push started must have Firebase before the push is read.
    fun resume(context: Context) {
        if (preferences(context).getBoolean(ON, false)) begin(context)
    }

    private fun begin(context: Context) {
        if (FirebaseApp.getApps(context).isNotEmpty()) return
        FirebaseApp.initializeApp(
            context.applicationContext,
            FirebaseOptions.Builder()
                .setApplicationId(BuildConfig.FIREBASE_APP_ID)
                .setApiKey(BuildConfig.FIREBASE_API_KEY)
                .setProjectId(BuildConfig.FIREBASE_PROJECT_ID)
                .setGcmSenderId(BuildConfig.FIREBASE_SENDER_ID)
                .build(),
        )
    }

    // The app's own words, whatever the push holds.
    fun show(context: Context) {
        if (!preferences(context).getBoolean(SHOWS, false)) return
        val manager = manager(context)
        manager.createNotificationChannel(
            NotificationChannel(
                MESSAGES,
                context.getString(R.string.push_channel),
                NotificationManager.IMPORTANCE_HIGH,
            ),
        )
        val open = context.packageManager.getLaunchIntentForPackage(context.packageName)
        manager.notify(
            1,
            android.app.Notification.Builder(context, MESSAGES)
                .setSmallIcon(R.drawable.ic_stat_garam)
                .setContentTitle(context.getString(R.string.push_message))
                .setContentIntent(
                    PendingIntent.getActivity(context, 0, open, PendingIntent.FLAG_IMMUTABLE),
                )
                .setAutoCancel(true)
                .build(),
        )
    }

    private fun preferences(context: Context) =
        context.getSharedPreferences(PREFERENCES, Context.MODE_PRIVATE)

    private fun manager(context: Context) =
        context.getSystemService(NotificationManager::class.java)
}

class PushService : FirebaseMessagingService() {
    // Firebase draws a message of the `notification` kind itself, with the
    // words it carries, while the app is not in front. With those fields
    // taken out every push comes to onMessageReceived.
    override fun handleIntent(intent: Intent) {
        intent.extras?.keySet().orEmpty()
            .filter { it.startsWith("gcm.n.") || it.startsWith("gcm.notification.") }
            .forEach(intent::removeExtra)
        super.handleIntent(intent)
    }

    override fun onMessageReceived(message: RemoteMessage) = Push.show(this)
}

// Stands in for Firebase's own provider, which the manifest takes out:
// that one begins Firebase in every process.
class PushStart : ContentProvider() {
    override fun onCreate(): Boolean {
        Push.resume(context!!)
        return true
    }

    override fun query(
        uri: Uri,
        projection: Array<out String>?,
        selection: String?,
        selectionArgs: Array<out String>?,
        sortOrder: String?,
    ): Cursor? = null

    override fun getType(uri: Uri): String? = null

    override fun insert(uri: Uri, values: ContentValues?): Uri? = null

    override fun delete(uri: Uri, selection: String?, selectionArgs: Array<out String>?) = 0

    override fun update(
        uri: Uri,
        values: ContentValues?,
        selection: String?,
        selectionArgs: Array<out String>?,
    ) = 0
}
