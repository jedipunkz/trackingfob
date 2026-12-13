// AGP 9 compiles Kotlin itself (built-in Kotlin), so the Kotlin Android plugin is not applied
// anywhere. AGP only has a runtime dependency on an older Kotlin Gradle plugin; putting the
// Kotlin Gradle plugin on the root build classpath pins the Kotlin compiler to the version
// in the version catalog (design 5.1: Kotlin 2.4.20).
buildscript {
    dependencies {
        classpath(libs.kotlin.gradle.plugin)
    }
}

plugins {
    alias(libs.plugins.android.application) apply false
    alias(libs.plugins.android.library) apply false
    alias(libs.plugins.kotlin.compose) apply false
    alias(libs.plugins.kotlin.serialization) apply false
    alias(libs.plugins.ksp) apply false
    alias(libs.plugins.hilt) apply false
    alias(libs.plugins.room3) apply false
}
