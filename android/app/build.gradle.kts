plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// Sürüm tek yerde, kök dizindeki Makefile'da duruyor (VERSION := 0.2.4).
val leviVersion: String = rootProject.file("../Makefile").readLines()
    .first { it.startsWith("VERSION :=") }
    .substringAfter(":=").trim()
val leviVersionCode: Int = leviVersion.split(".")
    .map { it.toInt() }
    .let { (major, minor, patch) -> major * 10000 + minor * 100 + patch }

android {
    namespace = "app.levidpi"
    compileSdk = 35

    defaultConfig {
        applicationId = "app.levidpi"
        minSdk = 26
        targetSdk = 35
        versionCode = leviVersionCode
        versionName = leviVersion
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            // Mağazaya çıkarken kendi anahtarınla imzala; şimdilik
            // doğrudan kurulabilsin diye hata ayıklama anahtarı kullanılıyor.
            signingConfig = signingConfigs.getByName("debug")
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
    // Go çekirdeği: kök dizinde `make android-lib` ile üretilir.
    implementation(files("libs/levidpi.aar"))
}
