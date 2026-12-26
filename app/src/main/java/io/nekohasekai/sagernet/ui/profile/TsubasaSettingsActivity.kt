package io.nekohasekai.sagernet.ui.profile

import android.os.Bundle
import android.widget.Toast
import androidx.preference.EditTextPreference
import androidx.preference.PreferenceFragmentCompat
import io.nekohasekai.sagernet.Key
import io.nekohasekai.sagernet.R
import io.nekohasekai.sagernet.database.DataStore
import io.nekohasekai.sagernet.database.preference.EditTextPreferenceModifiers
import io.nekohasekai.sagernet.fmt.tsubasa.TsubasaProfile
import io.nekohasekai.sagernet.fmt.tsubasa.asConfigBean
import io.nekohasekai.sagernet.fmt.tsubasa.asTsubasa
import io.nekohasekai.sagernet.ktx.onMainDispatcher
import moe.matsuri.nb4a.proxy.config.ConfigBean

class TsubasaSettingsActivity : ProfileSettingsActivity<ConfigBean>() {
    private val store get() = DataStore.profileCacheStore
    override fun createEntity() = ConfigBean()

    override fun ConfigBean.init() {
        val node = if (isTsubasa) asTsubasa() else null
        DataStore.profileName = node?.name.orEmpty()
        DataStore.serverAddress = node?.host.orEmpty()
        DataStore.serverPassword = node?.password.orEmpty()
        store.putString(Key.SERVER_PORT, (node?.port ?: 15300).toString())
        store.putString("tsubasaIp", node?.ip ?: "10.9.0.0/24")
        store.putString("tsubasaPaths", (node?.paths ?: 4).toString())
        store.putBoolean("tsubasaFec", node?.fec ?: true)
        store.putBoolean("tsubasaTls", node?.tlsPrefix ?: true)
    }

    private fun currentProfile() = TsubasaProfile(
        DataStore.serverAddress.trim().removeSurrounding("[", "]"),
        store.getString(Key.SERVER_PORT).orEmpty().toInt(),
        DataStore.serverPassword, DataStore.profileName.trim(),
        store.getString("tsubasaIp").orEmpty().trim(),
        store.getBoolean("tsubasaFec", true),
        store.getString("tsubasaPaths").orEmpty().toInt(),
        store.getBoolean("tsubasaTls", true)
    )

    override fun ConfigBean.serialize() {
        currentProfile().asConfigBean(this)
    }

    override suspend fun saveAndExit() {
        if (runCatching { currentProfile() }.isFailure) {
            onMainDispatcher {
                Toast.makeText(this@TsubasaSettingsActivity, R.string.tsubasa_invalid, Toast.LENGTH_LONG).show()
            }
            return
        }
        super.saveAndExit()
    }

    override fun PreferenceFragmentCompat.createPreferences(savedInstanceState: Bundle?, rootKey: String?) {
        addPreferencesFromResource(R.xml.tsubasa_preferences)
        findPreference<EditTextPreference>(Key.SERVER_PORT)!!.setOnBindEditTextListener(EditTextPreferenceModifiers.Port)
        findPreference<EditTextPreference>(Key.SERVER_PASSWORD)!!.summaryProvider = PasswordSummaryProvider
        findPreference<EditTextPreference>("tsubasaPaths")!!.setOnBindEditTextListener {
            it.inputType = android.text.InputType.TYPE_CLASS_NUMBER
        }
    }
}
