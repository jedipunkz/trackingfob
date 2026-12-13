# Navigation 3 keys are saved with kotlinx.serialization.
-keepclassmembers @kotlinx.serialization.Serializable class com.trackingfob.android.navigation.** {
    *** Companion;
    kotlinx.serialization.KSerializer serializer(...);
}
