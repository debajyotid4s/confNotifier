# Google sign-in: the Credential Manager finds its Play services part by name.
-if class androidx.credentials.CredentialManager
-keep class androidx.credentials.playservices.** { *; }

# Crash reports show real line numbers. The names come back through the uploaded mapping.
-keepattributes SourceFile,LineNumberTable
-renamesourcefileattribute SourceFile

# No debug logs in the released app.
-assumenosideeffects class android.util.Log {
    public static int d(...);
    public static int v(...);
}
