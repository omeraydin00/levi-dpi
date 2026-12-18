plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "app.levidpi"
    compileSdk = 35

    defaultConfig {
        applicationId = "app.levidpi"
        minSdk = 26
        targetSdk = 35
        versionCode = 1
        versionName = "0.1.0"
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
