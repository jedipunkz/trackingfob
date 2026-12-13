# kotlinx.serialization: keep generated serializers of the DTOs.
-keepclassmembers @kotlinx.serialization.Serializable class com.trackingfob.core.network.dto.** {
    *** Companion;
    kotlinx.serialization.KSerializer serializer(...);
}
-keep,includedescriptorclasses class com.trackingfob.core.network.dto.**$$serializer { *; }
