import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("com.android.application") version "8.13.2"
    kotlin("android") version "2.2.21"
    kotlin("kapt") version "2.2.21"
    id("org.jetbrains.kotlin.plugin.compose") version "2.2.21"
}

val labCa = layout.projectDirectory.file("../media/lab-state/ca.crt")
val documentCa = providers.environmentVariable("PHASE5_API_CA_FILE")
    .map { file(it) }.orElse(labCa.asFile)
val liveKitCa = providers.environmentVariable("PHASE6_LIVEKIT_CA_FILE")
    .map { file(it) }.orElse(labCa.asFile)
val labResources = layout.buildDirectory.dir("generated/labResources")
val stageLabCa by tasks.registering(Sync::class) {
    from(labCa) {
        into("raw")
        rename { "phase0_ca.crt" }
    }
    from(documentCa) {
        into("raw")
        rename { "phase5_api_ca.crt" }
    }
    from(liveKitCa) {
        into("raw")
        rename { "phase6_livekit_ca.crt" }
    }
    into(labResources)
}

android {
    namespace = "org.classroomstudio.feasibility"
    compileSdk = 36

    defaultConfig {
        applicationId = "org.classroomstudio.feasibility"
        minSdk = 29
        targetSdk = 36
        versionCode = 1
        versionName = "0.1"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    buildFeatures { compose = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    sourceSets.getByName("debug").res.srcDir(labResources)
}

kotlin { compilerOptions { jvmTarget = JvmTarget.JVM_17 } }

tasks.configureEach {
    if (name == "preDebugBuild") dependsOn(stageLabCa)
}

dependencies {
    implementation(platform("androidx.compose:compose-bom:2025.12.00"))
    implementation("androidx.activity:activity-compose:1.12.0")
    implementation("androidx.compose.material3:material3")
    implementation("io.livekit:livekit-android:2.32.0")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("androidx.room:room-runtime:2.8.4")
    kapt("androidx.room:room-compiler:2.8.4")

    androidTestImplementation(platform("androidx.compose:compose-bom:2025.12.00"))
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    androidTestImplementation("androidx.test.espresso:espresso-core:3.7.0")
    androidTestImplementation("androidx.test:runner:1.7.0")
}
