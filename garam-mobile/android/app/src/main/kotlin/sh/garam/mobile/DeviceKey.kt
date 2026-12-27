package sh.garam.mobile

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.math.BigInteger
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.PrivateKey
import java.security.Signature
import java.security.interfaces.ECPublicKey
import java.security.spec.ECGenParameterSpec

// The P-256 key the session is proved with (lib/auth/device_key.dart),
// kept by the Android Keystore, which gives no private key out.
object DeviceKey : MethodChannel.MethodCallHandler {
    private const val STORE = "AndroidKeyStore"
    private const val ALIAS = "sh.garam.mobile.session"

    override fun onMethodCall(call: MethodCall, result: MethodChannel.Result) {
        try {
            when (call.method) {
                "publicPoint" -> result.success(publicPoint())
                "sign" -> result.success(sign(call.arguments as ByteArray))
                "delete" -> {
                    store().deleteEntry(ALIAS)
                    result.success(null)
                }
                else -> result.notImplemented()
            }
        } catch (error: Exception) {
            result.error("key", error.toString(), null)
        }
    }

    private fun store() = KeyStore.getInstance(STORE).apply { load(null) }

    private fun make() {
        if (store().containsAlias(ALIAS)) return
        val spec = KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_SIGN)
            .setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1"))
            .setDigests(KeyProperties.DIGEST_SHA256)
            .build()
        KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, STORE).apply {
            initialize(spec)
            generateKeyPair()
        }
    }

    private fun publicPoint(): ByteArray {
        make()
        val point = (store().getCertificate(ALIAS).publicKey as ECPublicKey).w
        return byteArrayOf(4) + fixed(point.affineX) + fixed(point.affineY)
    }

    // A coordinate as 32 bytes, without the sign byte or with its zeros.
    private fun fixed(number: BigInteger): ByteArray {
        val bytes = number.toByteArray().takeLast(32).toByteArray()
        return ByteArray(32 - bytes.size) + bytes
    }

    private fun sign(message: ByteArray): ByteArray {
        make()
        return Signature.getInstance("SHA256withECDSA").run {
            initSign(store().getKey(ALIAS, null) as PrivateKey)
            update(message)
            sign()
        }
    }
}
