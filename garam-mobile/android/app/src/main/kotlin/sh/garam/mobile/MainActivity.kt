package sh.garam.mobile

import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

// The system's unlock prompt needs a fragment activity.
class MainActivity : FlutterFragmentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Not pictured until the app has read that its lock is off.
        pictured(false)
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        QrScanner.register(this, flutterEngine)
        Push.register(this, flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "sh.garam.mobile/key")
            .setMethodCallHandler(DeviceKey)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "sh.garam.mobile/device-keys")
            .setMethodCallHandler(PhoneKeys(this))
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "sh.garam.mobile/clock")
            .setMethodCallHandler { call, result ->
                if (call.method == "running") {
                    // Counts the time asleep, and nobody can set it.
                    result.success(SystemClock.elapsedRealtime())
                } else {
                    result.notImplemented()
                }
            }
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "sh.garam.mobile/recents")
            .setMethodCallHandler { call, result ->
                if (call.method == "pictured") {
                    pictured(call.arguments as Boolean)
                    result.success(null)
                } else {
                    result.notImplemented()
                }
            }
    }

    // Older Android has no such setting; the app's own cover is all there is.
    private fun pictured(allowed: Boolean) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            setRecentsScreenshotEnabled(allowed)
        }
    }
}
