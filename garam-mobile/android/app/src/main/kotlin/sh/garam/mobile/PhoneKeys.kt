package sh.garam.mobile

import android.app.Activity
import android.app.KeyguardManager
import android.hardware.biometrics.BiometricManager.Authenticators
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyInfo
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.security.keystore.UserNotAuthenticatedException
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.io.FileOutputStream
import java.math.BigInteger
import java.nio.ByteBuffer
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.PrivateKey
import java.security.Signature
import java.security.interfaces.ECPublicKey
import java.security.spec.ECGenParameterSpec
import java.security.spec.X509EncodedKeySpec
import java.util.concurrent.Executors
import javax.crypto.Cipher
import javax.crypto.KeyAgreement
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

// The keys this phone has as one of the account's devices
// (lib/devices/phone_keys.dart), kept by the Android Keystore, which
// gives no private key out. A receiving key the Keystore cannot hold is
// a file sealed by a key that it does, in the directory no backup takes
// (ADR-0461, ADR-0470).
class PhoneKeys(private val activity: Activity) : MethodChannel.MethodCallHandler {
    private class Refused(val code: String, message: String) : Exception(message)

    // Answers on the main thread, wherever the work was done.
    private inner class Answer(private val result: MethodChannel.Result) {
        fun success(value: Any?) = activity.runOnUiThread { result.success(value) }

        fun error(code: String, message: String) =
            activity.runOnUiThread { result.error(code, message, null) }

        fun notImplemented() = activity.runOnUiThread { result.notImplemented() }

        fun fail(error: Exception) {
            val code = when {
                error is Refused -> error.code
                error is KeyPermanentlyInvalidatedException -> "gone"
                error is UserNotAuthenticatedException || locked() -> "locked"
                else -> "key"
            }
            error(code, error.toString())
        }
    }

    override fun onMethodCall(call: MethodCall, result: MethodChannel.Result) {
        val answer = Answer(result)
        work.execute {
            try {
                handle(call, answer)
            } catch (error: Exception) {
                answer.fail(error)
            }
        }
    }

    private fun handle(call: MethodCall, answer: Answer) {
        when (call.method) {
            "stateDirectory" -> answer.success(stateDirectory())
            "begin" -> answer.success(begin(slot()))
            "beginNext" -> answer.success(begin(other(slot())))
            "adopt" -> answer.success(
                adopt(
                    call.argument<String>("account")!!,
                    call.argument<ByteArray>("identity")!!,
                ),
            )
            "discardNext" -> answer.success(remove(other(slot())))
            "own" -> answer.success(own(call.argument<String>("account")!!))
            "owner" -> answer.success(owned()?.first)
            "publicKey" -> answer.success(publicKey(slotOf(call), call.argument<String>("key")!!))
            "sign" -> sign(
                slotOf(call),
                call.argument<String>("key")!!,
                call.argument<ByteArray>("message")!!,
                call.argument<String>("reason")!!,
                answer,
            )
            "approvalAsks" -> answer.success(approvalAsks(slot()))
            "makeReceiving" -> answer.success(makeReceiving(slotOf(call), number(call)))
            "keepReceiving" -> answer.success(
                keep(
                    slotOf(call),
                    number(call),
                    call.argument<ByteArray>("public")!!,
                    call.argument<ByteArray>("private")!!,
                ),
            )
            "receiving" -> answer.success(receiving(slotOf(call), number(call)))
            "receivingPrivate" -> answer.success(receivingPrivate(slot(), number(call)))
            "agree" -> answer.success(agree(slot(), number(call), call.argument<ByteArray>("peer")!!))
            "removeReceiving" -> answer.success(removeReceiving(slot(), number(call)))
            "destroy" -> answer.success(destroy())
            else -> answer.notImplemented()
        }
    }

    private fun number(call: MethodCall) = call.argument<Int>("number")!!

    private fun store() = KeyStore.getInstance(STORE).apply { load(null) }

    private fun alias(name: String) = "sh.garam.mobile.$name"

    private fun receivingAlias(slot: String, number: Int) = alias("${slot}receiving.$number")

    private fun sealedFile(slot: String, number: Int) =
        File(activity.noBackupFilesDir, "$slot$SEALED$number")

    // There are two places for the keys, so that those of a new list are
    // made beside those in use. The owner's file names, on its second
    // line, the place in use where that is not the first.
    private fun owned(): Pair<String, String>? {
        if (!owner.exists()) return null
        val lines = owner.readText().split('\n')
        return lines[0] to lines.getOrElse(1) { "" }
    }

    private fun slot() = owned()?.second ?: ""

    private fun other(slot: String) = if (slot == "") SECOND else ""

    private fun slotOf(call: MethodCall) =
        if (call.argument<Boolean>("next") == true) other(slot()) else slot()

    private val owner get() = File(activity.noBackupFilesDir, "keys-owner")

    private fun keyguard() = activity.getSystemService(KeyguardManager::class.java)

    private fun locked() = keyguard().isDeviceLocked

    // Below Android 15 the app looks, and the key does not (ADR-0470).
    private fun requireUnlocked() {
        if (locked()) throw Refused("locked", "the phone is locked")
    }

    private fun KeyGenParameterSpec.Builder.whileUnlocked(): KeyGenParameterSpec.Builder {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.VANILLA_ICE_CREAM) {
            setUnlockedDeviceRequired(true)
        }
        return this
    }

    // For what the app keeps of each PC (lib/host/link/peer_state.dart).
    private fun stateDirectory(): String {
        val directory = File(activity.noBackupFilesDir, "peers")
        if (!directory.isDirectory && !directory.mkdirs()) {
            throw Refused("key", "the state directory was not made")
        }
        return directory.path
    }

    private fun begin(slot: String): Nothing? {
        if (!keyguard().isDeviceSecure) {
            throw Refused("no-lock", "the phone has no screen lock")
        }
        make("${slot}identity") {}
        make("${slot}approval") {
            setUserAuthenticationRequired(true)
            // No time of grace: each signature asks for the person.
            setUserAuthenticationParameters(
                0,
                KeyProperties.AUTH_BIOMETRIC_STRONG or KeyProperties.AUTH_DEVICE_CREDENTIAL,
            )
        }
        return null
    }

    private fun own(account: String): Nothing? {
        write(owner, account.toByteArray())
        return null
    }

    // One write moves the owner to the other place, and only then are the
    // old keys removed. A second ask finds the new ones in use.
    private fun adopt(account: String, identity: ByteArray): Nothing? {
        val current = slot()
        if (publicKey(current, "identity")?.contentEquals(identity) == true) {
            return remove(other(current))
        }
        val next = other(current)
        if (publicKey(next, "identity")?.contentEquals(identity) != true ||
            publicKey(next, "approval") == null
        ) {
            throw Refused("gone", "no keys of the new list")
        }
        val named = if (next == "") account else "$account\n$next"
        write(owner, named.toByteArray())
        return remove(current)
    }

    // A file is whole or is not there.
    private fun write(file: File, bytes: ByteArray) {
        val half = File(file.path + HALF)
        FileOutputStream(half).use {
            it.write(bytes)
            it.fd.sync()
        }
        if (!half.renameTo(file)) throw Refused("key", "a key file was not written")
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

    private fun publicKey(slot: String, name: String): ByteArray? {
        val certificate = store().getCertificate(alias("$slot$name")) ?: return null
        val point = (certificate.publicKey as ECPublicKey).w
        return byteArrayOf(4) + fixed(point.affineX) + fixed(point.affineY)
    }

    // A coordinate in 32 bytes, its sign byte dropped or zeros added.
    private fun fixed(number: BigInteger): ByteArray {
        val bytes = number.toByteArray().takeLast(32).toByteArray()
        return ByteArray(32 - bytes.size) + bytes
    }

    private fun privateKey(name: String): PrivateKey =
        store().getKey(alias(name), null) as PrivateKey?
            ?: throw Refused("gone", "no $name key")

    // What the Keystore asks before the approval key signs.
    private fun approvalAsks(slot: String): Map<String, Any> {
        val key = privateKey("${slot}approval")
        val info = KeyFactory.getInstance(key.algorithm, STORE).getKeySpec(key, KeyInfo::class.java)
        return mapOf(
            "required" to info.isUserAuthenticationRequired,
            "seconds" to info.userAuthenticationValidityDurationSeconds,
        )
    }

    private fun sign(slot: String, name: String, message: ByteArray, reason: String, answer: Answer) {
        val signature =
            Signature.getInstance("SHA256withECDSA").apply { initSign(privateKey("$slot$name")) }
        if (name != "approval") {
            signature.update(message)
            answer.success(signature.sign())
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
            work,
            object : BiometricPrompt.AuthenticationCallback() {
                override fun onAuthenticationSucceeded(done: BiometricPrompt.AuthenticationResult) {
                    try {
                        val unlocked = done.cryptoObject!!.signature!!
                        unlocked.update(message)
                        answer.success(unlocked.sign())
                    } catch (error: Exception) {
                        answer.fail(error)
                    }
                }

                override fun onAuthenticationError(code: Int, said: CharSequence) {
                    val cancelled = code == BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED ||
                        code == BiometricPrompt.BIOMETRIC_ERROR_CANCELED
                    answer.error(if (cancelled) "cancelled" else "key", "$code $said")
                }
            },
        )
    }

    private fun refuseTaken(slot: String, number: Int) {
        if (store().containsAlias(receivingAlias(slot, number)) || sealedFile(slot, number).exists()) {
            throw Refused("taken", "receiving key $number is there already")
        }
    }

    // False where the Keystore cannot hold an X25519 key and agree with
    // it, which the version of Android alone does not say.
    private fun makeReceiving(slot: String, number: Int): Boolean {
        refuseTaken(slot, number)
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return false
        requireUnlocked()
        return try {
            val spec = KeyGenParameterSpec.Builder(receivingAlias(slot, number), KeyProperties.PURPOSE_AGREE_KEY)
                .setAlgorithmParameterSpec(ECGenParameterSpec("x25519"))
                .whileUnlocked()
                .build()
            KeyPairGenerator.getInstance("XDH", STORE).apply {
                initialize(spec)
                generateKeyPair()
            }
            // The base point, so that a key that cannot agree shows now.
            agree(slot, number, ByteArray(32).also { it[0] = 9 })
            true
        } catch (error: Exception) {
            store().deleteEntry(receivingAlias(slot, number))
            false
        }
    }

    // The peer is one the caller found fit to agree with, so whatever
    // fails here is the key's and is raised.
    private fun agree(slot: String, number: Int, peer: ByteArray): ByteArray {
        requireUnlocked()
        val key = store().getKey(receivingAlias(slot, number), null) as PrivateKey?
            ?: throw Refused("gone", "no receiving key")
        val other = KeyFactory.getInstance("XDH")
            .generatePublic(X509EncodedKeySpec(X25519_PREFIX + peer))
        return KeyAgreement.getInstance("XDH", STORE).run {
            init(key)
            doPhase(other, true)
            generateSecret()
        }
    }

    // The key that seals receiving keys, made only to store one.
    private fun sealing(): SecretKey? = store().getKey(alias("sealing"), null) as SecretKey?

    private fun newSealing(): SecretKey {
        val spec = KeyGenParameterSpec.Builder(
            alias("sealing"),
            KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
        )
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .whileUnlocked()
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, STORE).run {
            init(spec)
            generateKey()
        }
    }

    // The file is its format, the public key, the nonce and the sealed
    // private key, the last bound to the format, the number and the
    // public key.
    private fun bound(number: Int, public: ByteArray) =
        byteArrayOf(FORMAT) + ByteBuffer.allocate(4).putInt(number).array() + public

    private fun keep(slot: String, number: Int, public: ByteArray, private: ByteArray): Nothing? {
        try {
            refuseTaken(slot, number)
            requireUnlocked()
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, sealing() ?: newSealing())
            cipher.updateAAD(bound(number, public))
            val sealed = cipher.doFinal(private)
            write(sealedFile(slot, number), byteArrayOf(FORMAT) + public + cipher.iv + sealed)
        } finally {
            private.fill(0)
        }
        return null
    }

    private fun kept(slot: String, number: Int): ByteArray? {
        val file = sealedFile(slot, number)
        if (!file.exists()) return null
        val bytes = file.readBytes()
        if (bytes.size != KEPT_BYTES || bytes[0] != FORMAT) {
            throw Refused("gone", "receiving key $number is not readable")
        }
        return bytes
    }

    // Where the key is, whatever Android the phone has by now.
    private fun receiving(slot: String, number: Int): Map<String, Any>? {
        store().getCertificate(receivingAlias(slot, number))?.let {
            return mapOf("public" to it.publicKey.encoded.takeLast(32).toByteArray(), "held" to true)
        }
        val bytes = kept(slot, number) ?: return null
        return mapOf("public" to bytes.copyOfRange(1, 33), "held" to false)
    }

    private fun receivingPrivate(slot: String, number: Int): ByteArray {
        requireUnlocked()
        val bytes = kept(slot, number) ?: throw Refused("gone", "no receiving key")
        val key = sealing() ?: throw Refused("gone", "no sealing key")
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(128, bytes, 33, 12))
        cipher.updateAAD(bound(number, bytes.copyOfRange(1, 33)))
        return cipher.doFinal(bytes, 45, bytes.size - 45)
    }

    private fun delete(file: File) {
        if (!file.delete() && file.exists()) throw Refused("key", "a key file was not removed")
    }

    private fun removeReceiving(slot: String, number: Int): Nothing? {
        store().deleteEntry(receivingAlias(slot, number))
        delete(sealedFile(slot, number))
        return null
    }

    // The keys of one place. The sealing key is both places' and stays.
    private fun remove(slot: String): Nothing? {
        val store = store()
        for (name in store.aliases().toList()) {
            if (name == alias("${slot}identity") || name == alias("${slot}approval") ||
                name.startsWith(alias("${slot}receiving."))
            ) {
                store.deleteEntry(name)
            }
        }
        activity.noBackupFilesDir.listFiles()
            ?.filter { it.name.startsWith("$slot$SEALED") }
            ?.forEach { delete(it) }
        return null
    }

    // The owner goes first: what a failure leaves behind is nobody's.
    private fun destroy(): Nothing? {
        delete(owner)
        remove("")
        remove(SECOND)
        store().deleteEntry(alias("sealing"))
        activity.noBackupFilesDir.listFiles()
            ?.filter { it.name.endsWith(HALF) }
            ?.forEach { delete(it) }
        return null
    }

    private companion object {
        const val STORE = "AndroidKeyStore"
        const val SEALED = "receiving-"
        const val SECOND = "b."
        const val HALF = ".half"
        const val FORMAT: Byte = 1

        // The format, the public key, the nonce, the key and the tag.
        const val KEPT_BYTES = 1 + 32 + 12 + 32 + 16

        // What X.509 has before an X25519 public key (RFC 8410).
        val X25519_PREFIX = byteArrayOf(0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x6e, 0x03, 0x21, 0x00)

        // One thread, so that no two calls change the keys at once.
        val work = Executors.newSingleThreadExecutor()
    }
}
