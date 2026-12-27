package sh.garam.mobile

import android.app.Activity
import android.app.KeyguardManager
import android.hardware.biometrics.BiometricManager.Authenticators
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.math.BigInteger
import java.security.InvalidKeyException
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.PrivateKey
import java.security.Signature
import java.security.interfaces.ECPublicKey
import java.security.spec.ECGenParameterSpec
import java.security.spec.X509EncodedKeySpec
import javax.crypto.Cipher
import javax.crypto.KeyAgreement
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

// The keys this phone has as one of the account's devices
// (lib/devices/phone_keys.dart), kept by the Android Keystore, which
// gives no private key out. From Android 13 it holds the receiving key
// too; before, that key is a file sealed by one the Keystore holds, in
// the directory no backup takes.
class PhoneKeys(private val activity: Activity) : MethodChannel.MethodCallHandler {
    private class Refused(val code: String, message: String) : Exception(message)

    override fun onMethodCall(call: MethodCall, result: MethodChannel.Result) {
        try {
            when (call.method) {
                "begin" -> result.success(begin())
                "publicKey" -> result.success(publicKey(call.argument<String>("key")!!))
                "sign" -> sign(
                    call.argument<String>("key")!!,
                    call.argument<ByteArray>("message")!!,
                    call.argument<String>("reason")!!,
                    result,
                )
                "holdsX25519" -> result.success(holdsX25519)
                "makeReceiving" -> result.success(makeReceiving(number(call)))
                "keepReceiving" -> result.success(
                    keep(
                        number(call),
                        call.argument<ByteArray>("public")!!,
                        call.argument<ByteArray>("private")!!,
                    ),
                )
                "receivingPublic" -> result.success(receivingPublic(number(call)))
                "receivingPrivate" -> result.success(receivingPrivate(number(call)))
                "agree" -> result.success(agree(number(call), call.argument<ByteArray>("peer")!!))
                "removeReceiving" -> result.success(removeReceiving(number(call)))
                "destroy" -> result.success(destroy())
                else -> result.notImplemented()
            }
        } catch (error: Exception) {
            fail(result, error)
        }
    }

    private fun fail(result: MethodChannel.Result, error: Exception) {
        val code = when (error) {
            is Refused -> error.code
            is KeyPermanentlyInvalidatedException -> "gone"
            else -> "key"
        }
        result.error(code, error.toString(), null)
    }

    private val holdsX25519 get() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU

    private fun number(call: MethodCall) = call.argument<Int>("number")!!

    private fun store() = KeyStore.getInstance(STORE).apply { load(null) }

    private fun alias(name: String) = "sh.garam.mobile.$name"

    private fun sealedFile(number: Int) = File(activity.noBackupFilesDir, "$SEALED$number")

    private fun begin(): Nothing? {
        if (!activity.getSystemService(KeyguardManager::class.java).isDeviceSecure) {
            throw Refused("no-lock", "the phone has no screen lock")
        }
        make("identity") {}
        make("approval") {
            setUserAuthenticationRequired(true)
            // No time of grace: the person is asked for at each signature.
            setUserAuthenticationParameters(
                0,
                KeyProperties.AUTH_BIOMETRIC_STRONG or KeyProperties.AUTH_DEVICE_CREDENTIAL,
            )
        }
        return null
    }

    private fun make(name: String, more: KeyGenParameterSpec.Builder.() -> Unit) {
        val spec = KeyGenParameterSpec.Builder(alias(name), KeyProperties.PURPOSE_SIGN)
            .setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1"))
            .setDigests(KeyProperties.DIGEST_SHA256)
            .apply(more)
            .build()
        KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, STORE).apply {
            initialize(spec)
            generateKeyPair()
        }
    }

    private fun publicKey(name: String): ByteArray? {
        val certificate = store().getCertificate(alias(name)) ?: return null
        val point = (certificate.publicKey as ECPublicKey).w
        return byteArrayOf(4) + fixed(point.affineX) + fixed(point.affineY)
    }

    // A coordinate as 32 bytes, without the sign byte or with its zeros.
    private fun fixed(number: BigInteger): ByteArray {
        val bytes = number.toByteArray().takeLast(32).toByteArray()
        return ByteArray(32 - bytes.size) + bytes
    }

    private fun sign(name: String, message: ByteArray, reason: String, result: MethodChannel.Result) {
        val key = store().getKey(alias(name), null) as PrivateKey?
            ?: throw Refused("gone", "no $name key")
        val signature = Signature.getInstance("SHA256withECDSA").apply { initSign(key) }
        if (name != "approval") {
            signature.update(message)
            result.success(signature.sign())
            return
        }
        // The key signs only for the operation the prompt lets through.
        val prompt = BiometricPrompt.Builder(activity)
            .setTitle(reason)
            .setAllowedAuthenticators(Authenticators.BIOMETRIC_STRONG or Authenticators.DEVICE_CREDENTIAL)
            .build()
        prompt.authenticate(
            BiometricPrompt.CryptoObject(signature),
            CancellationSignal(),
            activity.mainExecutor,
            object : BiometricPrompt.AuthenticationCallback() {
                override fun onAuthenticationSucceeded(done: BiometricPrompt.AuthenticationResult) {
                    try {
                        val unlocked = done.cryptoObject!!.signature!!
                        unlocked.update(message)
                        result.success(unlocked.sign())
                    } catch (error: Exception) {
                        fail(result, error)
                    }
                }

                override fun onAuthenticationError(code: Int, said: CharSequence) {
                    val cancelled = code == BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED ||
                        code == BiometricPrompt.BIOMETRIC_ERROR_CANCELED
                    result.error(if (cancelled) "cancelled" else "key", "$code $said", null)
                }
            },
        )
    }

    private fun makeReceiving(number: Int): Nothing? {
        check(holdsX25519)
        val spec = KeyGenParameterSpec.Builder(alias("receiving.$number"), KeyProperties.PURPOSE_AGREE_KEY)
            .setAlgorithmParameterSpec(ECGenParameterSpec("x25519"))
            .setUnlockedDeviceRequired(true)
            .build()
        KeyPairGenerator.getInstance("XDH", STORE).apply {
            initialize(spec)
            generateKeyPair()
        }
        return null
    }

    private fun agree(number: Int, peer: ByteArray): ByteArray? {
        val key = store().getKey(alias("receiving.$number"), null) as PrivateKey?
            ?: throw Refused("gone", "no receiving key")
        return try {
            val other = KeyFactory.getInstance("XDH")
                .generatePublic(X509EncodedKeySpec(X25519_PREFIX + peer))
            KeyAgreement.getInstance("XDH", STORE).run {
                init(key)
                doPhase(other, true)
                generateSecret()
            }.takeIf { secret -> secret.any { it != 0.toByte() } }
        } catch (error: InvalidKeyException) {
            // A peer of low order, which agrees on nothing.
            null
        }
    }

    // The key that seals the receiving keys before Android 13.
    private fun sealing(): SecretKey {
        (store().getKey(alias("sealing"), null) as SecretKey?)?.let { return it }
        val spec = KeyGenParameterSpec.Builder(
            alias("sealing"),
            KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
        )
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setUnlockedDeviceRequired(true)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, STORE).run {
            init(spec)
            generateKey()
        }
    }

    // The file is the public key, the nonce and the sealed private key,
    // bound to each other and to the number.
    private fun keep(number: Int, public: ByteArray, private: ByteArray): Nothing? {
        try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, sealing())
            cipher.updateAAD(byteArrayOf(number.toByte()) + public)
            val sealed = cipher.doFinal(private)
            sealedFile(number).writeBytes(public + cipher.iv + sealed)
        } finally {
            private.fill(0)
        }
        return null
    }

    private fun receivingPublic(number: Int): ByteArray? {
        if (holdsX25519) {
            val certificate = store().getCertificate(alias("receiving.$number")) ?: return null
            return certificate.publicKey.encoded.takeLast(32).toByteArray()
        }
        val file = sealedFile(number)
        return if (file.exists()) file.readBytes().copyOfRange(0, 32) else null
    }

    private fun receivingPrivate(number: Int): ByteArray {
        val file = sealedFile(number)
        if (!file.exists()) throw Refused("gone", "no receiving key")
        val kept = file.readBytes()
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, sealing(), GCMParameterSpec(128, kept, 32, 12))
        cipher.updateAAD(byteArrayOf(number.toByte()) + kept.copyOfRange(0, 32))
        return cipher.doFinal(kept, 44, kept.size - 44)
    }

    private fun removeReceiving(number: Int): Nothing? {
        store().deleteEntry(alias("receiving.$number"))
        sealedFile(number).delete()
        return null
    }

    private fun destroy(): Nothing? {
        val store = store()
        for (name in store.aliases().toList()) {
            if (name == alias("identity") || name == alias("approval") ||
                name == alias("sealing") || name.startsWith(alias("receiving."))
            ) {
                store.deleteEntry(name)
            }
        }
        activity.noBackupFilesDir.listFiles()
            ?.filter { it.name.startsWith(SEALED) }
            ?.forEach { it.delete() }
        return null
    }

    private companion object {
        const val STORE = "AndroidKeyStore"
        const val SEALED = "receiving-"

        // An X25519 public key as X.509 has it (RFC 8410), before its bytes.
        val X25519_PREFIX = byteArrayOf(0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x6e, 0x03, 0x21, 0x00)
    }
}
