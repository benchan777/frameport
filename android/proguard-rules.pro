# bridge_android.c exports Java_app_frameport_Main_call by name.
-keep,allowoptimization class app.frameport.Main {
    private static native byte[] call(int, byte[]);
}
