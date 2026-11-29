import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// Релизная подпись нужна, чтобы APK можно было обновлять без переустановки:
// Android не даёт обновить приложение другим ключом. Пароль ключа хранится вне
// репозитория в keystore.properties; без него собирается debug-вариант.
val keystoreFile = rootProject.file("keystore/homecraft.jks")
val keystoreProps = Properties().apply {
    val file = rootProject.file("keystore.properties")
    if (file.exists()) file.inputStream().use { load(it) }
}

android {
    namespace = "ru.p7z.homecraft.companion"
    compileSdk = 35

    defaultConfig {
        applicationId = "ru.p7z.homecraft.companion"
        minSdk = 26 // PojavLauncher требует Android 8.0+, младше смысла нет
        targetSdk = 35
        versionCode = 2
        versionName = "1.0.1"
    }

    signingConfigs {
        if (keystoreFile.exists() && keystoreProps.getProperty("storePassword") != null) {
            create("release") {
                storeFile = keystoreFile
                storePassword = keystoreProps.getProperty("storePassword")
                keyAlias = keystoreProps.getProperty("keyAlias")
                keyPassword = keystoreProps.getProperty("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            isShrinkResources = false
            signingConfig = signingConfigs.findByName("release")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlinOptions {
        jvmTarget = "17"
    }
}

dependencies {
    implementation("androidx.appcompat:appcompat:1.7.0")

    // Юнит-тесты идут на JVM: org.json в android.jar — заглушка, нужен настоящий.
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}
