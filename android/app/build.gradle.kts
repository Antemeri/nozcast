import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
    alias(libs.plugins.ksp) // génère le code de la base Room
}

// Adresse et jeton du serveur de dev, lus dans local.properties (jamais partagé).
// Ils ne servent qu'au build debug ; la version release ne contient que des champs vides.
val localProperties = Properties().apply {
    val file = rootProject.file("local.properties")
    if (file.exists()) file.inputStream().use { load(it) }
}

// Clé qui signe l'appli installée sur le téléphone, lue dans keystore.properties (ignoré par Git).
// Modèle : keystore.properties.example. Sans ce fichier, l'APK release n'est pas signé.
val keystoreProperties = Properties().apply {
    val file = rootProject.file("keystore.properties")
    if (file.exists()) file.inputStream().use { load(it) }
}

fun localString(key: String) = "\"${localProperties.getProperty(key, "").trim()}\""

android {
    namespace = "io.github.antemeri.nozcast"
    compileSdk {
        version = release(37)
    }

    defaultConfig {
        applicationId = "io.github.antemeri.nozcast"
        minSdk = 24
        targetSdk = 37
        versionCode = 7
        versionName = "0.5.0"

        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    signingConfigs {
        if (!keystoreProperties.isEmpty()) {
            create("phone") {
                // Un seul mot de passe pour le fichier de clés et pour la clé, comme le crée keytool par défaut.
                val secret = keystoreProperties.getProperty("password")
                storeFile = rootProject.file(keystoreProperties.getProperty("storeFile"))
                storePassword = secret
                keyAlias = keystoreProperties.getProperty("alias", "nozcast")
                keyPassword = secret
            }
        }
    }

    buildTypes {
        debug {
            buildConfigField("String", "DEBUG_SERVER_URL", localString("nozcast.debug.url"))
            buildConfigField("String", "DEBUG_SERVER_TOKEN", localString("nozcast.debug.token"))
        }
        release {
            signingConfig = signingConfigs.findByName("phone")
            buildConfigField("String", "DEBUG_SERVER_URL", "\"\"")
            buildConfigField("String", "DEBUG_SERVER_TOKEN", "\"\"")
            optimization {
                enable = true
                packageScope = setOf("androidx.**", "kotlin.**", "kotlinx.**")
            }
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_11
        targetCompatibility = JavaVersion.VERSION_11
    }
    androidResources {
        generateLocaleConfig = true
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    testOptions {
        // Les messages du système (« Connection refused ») doivent être les mêmes sur un PC en français.
        unitTests.all { it.environment("LC_ALL", "C.UTF-8") }
    }
    lint {
        // La recherche vocale (« lance X sur Nozcast ») n'existe pas : l'annoncer à Android serait mentir.
        disable += "MissingIntentFilterForMediaSearch"
    }
    // Exigé par F-Droid et IzzyOnDroid : retire le bloc de métadonnées chiffré destiné au Play Store.
    dependenciesInfo {
        includeInApk = false
        includeInBundle = false
    }
}

// Garde une trace du format de la base, utile le jour où il changera.
ksp {
    arg("room.schemaLocation", "$projectDir/schemas")
}

dependencies {
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.graphics)
    implementation(libs.androidx.compose.ui.tooling.preview)
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.datastore.preferences)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.media3.exoplayer)
    implementation(libs.androidx.media3.okhttp)
    implementation(libs.androidx.media3.session)
    implementation(libs.androidx.navigation.compose)
    implementation(libs.androidx.palette)
    implementation(libs.androidx.room.runtime)
    implementation(libs.androidx.sqlite.framework)
    implementation(libs.androidx.work.runtime)
    implementation(libs.coil.compose)
    implementation(libs.coil.network.okhttp)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)
    implementation(libs.retrofit)
    implementation(libs.retrofit.serialization)
    implementation(libs.zxing.embedded)
    ksp(libs.androidx.room.compiler)
    testImplementation(libs.junit)
    testImplementation(libs.okhttp.mockwebserver)
    androidTestImplementation(platform(libs.androidx.compose.bom))
    androidTestImplementation(libs.androidx.compose.ui.test.junit4)
    androidTestImplementation(libs.androidx.espresso.core)
    androidTestImplementation(libs.androidx.junit)
    debugImplementation(libs.androidx.compose.ui.test.manifest)
    debugImplementation(libs.androidx.compose.ui.tooling)
}