package io.github.antemeri.nozcast.settings

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.io.IOException
import java.security.GeneralSecurityException
import java.security.KeyStore
import java.security.ProviderException
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** Échec du chiffrement dans le Keystore Android (clé corrompue ou puce indisponible). */
class TokenEncryptionException(cause: Throwable) : IOException("Android Keystore error", cause)

/**
 * Chiffre le jeton avec une clé du « Keystore » Android. Cette clé est gardée par le système,
 * souvent dans une puce dédiée : l'appli peut s'en servir, mais personne ne peut la copier.
 */
class TokenCipher {
    fun encrypt(text: String): String = try {
        encryptWith(key(), text)
    } catch (first: Exception) {
        if (!isKeystoreError(first)) throw first
        // Clé corrompue après une mise à jour système : on la régénère une fois.
        try {
            deleteKey()
            encryptWith(key(), text)
        } catch (second: Exception) {
            if (isKeystoreError(second)) throw TokenEncryptionException(second)
            throw second
        }
    }

    private fun encryptWith(secret: SecretKey, text: String): String {
        val cipher = Cipher.getInstance(TRANSFORMATION).apply { init(Cipher.ENCRYPT_MODE, secret) }
        val encrypted = cipher.doFinal(text.toByteArray())
        return Base64.encodeToString(cipher.iv + encrypted, Base64.NO_WRAP)
    }

    /** Renvoie null si le texte est illisible, par exemple si la clé a été effacée ou corrompue. */
    fun decrypt(text: String): String? = try {
        val bytes = Base64.decode(text, Base64.NO_WRAP)
        if (bytes.size <= IV_BYTES) return null
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(TAG_BITS, bytes, 0, IV_BYTES))
        String(cipher.doFinal(bytes, IV_BYTES, bytes.size - IV_BYTES))
    } catch (e: Exception) {
        if (isKeystoreError(e) || e is IllegalArgumentException) null else throw e
    }

    private fun isKeystoreError(e: Throwable) =
        e is GeneralSecurityException || e is ProviderException || e is IOException

    private fun deleteKey() {
        try {
            val store = KeyStore.getInstance(KEYSTORE).apply { load(null) }
            if (store.containsAlias(ALIAS)) store.deleteEntry(ALIAS)
        } catch (_: Exception) {
            // La régénération tentera quand même de créer la clé.
        }
    }

    private fun key(): SecretKey {
        val store = KeyStore.getInstance(KEYSTORE).apply { load(null) }
        (store.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        val spec = KeyGenParameterSpec.Builder(
            ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
        )
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE)
            .apply { init(spec) }
            .generateKey()
    }

    private companion object {
        const val KEYSTORE = "AndroidKeyStore"
        const val ALIAS = "nozcast_token"
        const val TRANSFORMATION = "AES/GCM/NoPadding"
        const val TAG_BITS = 128
        const val IV_BYTES = 12
    }
}
