// 브라우저에서 화면을 개발·시험하기 위한 작은 서버 (앱에는 들어가지 않음)
plugins {
    kotlin("jvm")
    application
}

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

kotlin {
    compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) }
}

dependencies {
    implementation(project(":engine"))
}

application {
    mainClass.set("app.diskcleanuphelper.dev.DevServerKt")
}
