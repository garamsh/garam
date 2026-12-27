package sh.garam.mobile

import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine

// A build without remote use has no camera (app/build.gradle.kts).
object QrScanner {
    fun register(activity: FlutterFragmentActivity, engine: FlutterEngine) = Unit
}
