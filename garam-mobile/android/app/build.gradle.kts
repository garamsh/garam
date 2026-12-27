plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and
    // Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

// The store's upload key comes from the environment, never from the
// repository. A release is signed with it or is not built.
val keystore = providers.environmentVariable("GARAM_UPLOAD_KEYSTORE").orNull
val keystorePassword =
    providers.environmentVariable("GARAM_UPLOAD_KEYSTORE_PASSWORD").orNull
val uploadKey = !keystore.isNullOrEmpty() && !keystorePassword.isNullOrEmpty()

android {
    namespace = "sh.garam.mobile"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "sh.garam.mobile"
        // Android 11, the lowest the app supports (ADR-0458).
        minSdk = 30
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    signingConfigs {
        if (uploadKey) {
            create("upload") {
                storeFile = file(keystore!!)
                storePassword = keystorePassword
                keyAlias = providers
                    .environmentVariable("GARAM_UPLOAD_KEY_ALIAS")
                    .orNull ?: "upload"
                keyPassword = providers
                    .environmentVariable("GARAM_UPLOAD_KEY_PASSWORD")
                    .orNull ?: keystorePassword
            }
        }
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("upload")
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}

gradle.taskGraph.whenReady {
    val release = Regex("(assemble|bundle|package)Release.*")
    if (!uploadKey && allTasks.any { it.project == project && release.matches(it.name) }) {
        throw GradleException(
            "A release is signed with the upload key: set " +
                "GARAM_UPLOAD_KEYSTORE and GARAM_UPLOAD_KEYSTORE_PASSWORD.",
        )
    }
}
