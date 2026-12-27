package sh.garam.mobile

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.Settings
import android.view.View
import androidx.activity.result.ActivityResultLauncher
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.Camera
import androidx.camera.core.CameraSelector
import androidx.camera.core.CameraState
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.core.content.ContextCompat
import com.google.zxing.BinaryBitmap
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.ReaderException
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import io.flutter.plugin.common.StandardMessageCodec
import io.flutter.plugin.platform.PlatformView
import io.flutter.plugin.platform.PlatformViewFactory
import java.util.concurrent.Executors

// The camera's view that reads QR codes (lib/devices/phone_scanner.dart).
// It hands on the text of a code and keeps no frame.
object QrScanner {
    fun register(activity: FlutterFragmentActivity, engine: FlutterEngine) {
        engine.platformViewsController.registry.registerViewFactory(
            "sh.garam.mobile/qr",
            object : PlatformViewFactory(StandardMessageCodec.INSTANCE) {
                override fun create(context: Context, viewId: Int, args: Any?): PlatformView =
                    QrView(activity, engine.dartExecutor.binaryMessenger, viewId)
            },
        )
    }
}

private class QrView(
    private val activity: FlutterFragmentActivity,
    messenger: BinaryMessenger,
    id: Int,
) : PlatformView, MethodChannel.MethodCallHandler {
    private val preview = PreviewView(activity).apply {
        // A surface of its own would not be drawn within Flutter's.
        implementationMode = PreviewView.ImplementationMode.COMPATIBLE
    }
    private val channel = MethodChannel(messenger, "sh.garam.mobile/qr/$id")
    private val analyzer = Executors.newSingleThreadExecutor()
    private var camera: ProcessCameraProvider? = null
    private var wanted = false
    private var asked = false
    private var asking = false

    private val permission: ActivityResultLauncher<String> =
        activity.activityResultRegistry.register(
            "sh.garam.mobile.qr.$id",
            ActivityResultContracts.RequestPermission(),
        ) { granted ->
            asking = false
            if (!granted) {
                channel.invokeMethod("denied", null)
            } else if (wanted) {
                bind()
            }
        }

    init {
        channel.setMethodCallHandler(this)
    }

    override fun getView(): View = preview

    override fun onMethodCall(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "start" -> start()
            "stop" -> stop()
            "settings" -> activity.startActivity(
                Intent(
                    Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                    Uri.fromParts("package", activity.packageName, null),
                ),
            )
            else -> return result.notImplemented()
        }
        result.success(null)
    }

    private fun start() {
        wanted = true
        val held = ContextCompat.checkSelfPermission(activity, Manifest.permission.CAMERA)
        when {
            held == PackageManager.PERMISSION_GRANTED -> {
                channel.invokeMethod("allowed", null)
                bind()
            }
            asking -> Unit
            // Asked once by this screen; after that the settings have it.
            asked -> channel.invokeMethod("denied", null)
            else -> {
                asked = true
                asking = true
                permission.launch(Manifest.permission.CAMERA)
            }
        }
    }

    private fun stop() {
        wanted = false
        camera?.unbindAll()
    }

    private fun bind() {
        val provider = ProcessCameraProvider.getInstance(activity)
        provider.addListener({
            if (!wanted) return@addListener
            // A phone without a back camera, or one that will not start.
            try {
                val bound = provider.get()
                camera = bound
                val shown = Preview.Builder().build()
                shown.setSurfaceProvider(preview.surfaceProvider)
                val frames = ImageAnalysis.Builder()
                    .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                    .build()
                frames.setAnalyzer(analyzer, ::read)
                bound.unbindAll()
                watch(
                    bound.bindToLifecycle(
                        activity, CameraSelector.DEFAULT_BACK_CAMERA, shown, frames,
                    ),
                )
            } catch (error: Exception) {
                channel.invokeMethod("failed", null)
            }
        }, ContextCompat.getMainExecutor(activity))
    }

    // A camera that is bound may still not open, and may open later.
    private fun watch(bound: Camera) {
        val state = bound.cameraInfo.cameraState
        state.removeObservers(activity)
        state.observe(activity) {
            if (!wanted) return@observe
            if (it.error != null) {
                channel.invokeMethod("failed", null)
            } else if (it.type == CameraState.Type.OPEN) {
                channel.invokeMethod("allowed", null)
            }
        }
    }

    // The first plane of a frame is its brightness, which is all a code needs.
    private fun read(image: ImageProxy) {
        image.use {
            val plane = it.planes[0]
            val bytes = ByteArray(plane.rowStride * it.height)
            plane.buffer.get(bytes, 0, minOf(bytes.size, plane.buffer.remaining()))
            val source = PlanarYUVLuminanceSource(
                bytes, plane.rowStride, it.height, 0, 0, it.width, it.height, false,
            )
            val text = try {
                QRCodeReader().decode(BinaryBitmap(HybridBinarizer(source))).text
            } catch (none: ReaderException) {
                return
            }
            activity.runOnUiThread { if (wanted) channel.invokeMethod("read", text) }
        }
    }

    override fun dispose() {
        stop()
        channel.setMethodCallHandler(null)
        permission.unregister()
        analyzer.shutdown()
    }
}
