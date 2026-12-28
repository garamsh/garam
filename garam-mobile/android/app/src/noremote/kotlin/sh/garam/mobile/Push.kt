package sh.garam.mobile

import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine

// A build without remote use has nothing to be woken for.
object Push {
    @Suppress("UNUSED_PARAMETER")
    fun register(activity: FlutterFragmentActivity, engine: FlutterEngine) = Unit
}
