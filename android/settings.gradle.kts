pluginManagement {
    repositories {
        google {
            content {
                includeGroupByRegex("com\\.android.*")
                includeGroupByRegex("com\\.google.*")
                includeGroupByRegex("androidx.*")
            }
        }
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}

rootProject.name = "trackingfob"

include(":app")
include(":core:network")
include(":core:database")
include(":core:data")
include(":core:ui")
include(":feature:auth")
include(":feature:feeds")
include(":feature:reader")
include(":feature:recommendations")
include(":feature:settings")
