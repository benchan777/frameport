#include <jni.h>
#include <stdlib.h>
#include "_cgo_export.h"

JNIEXPORT jbyteArray JNICALL Java_app_frameport_Main_call(JNIEnv *env, jclass cls, jint op, jbyteArray in) {
    jsize n = (*env)->GetArrayLength(env,in);
    // Never pin Java storage while a camera operation is running.
    unsigned char *copy = malloc(n ? n : 1);
    if (!copy) return NULL;
    (*env)->GetByteArrayRegion(env,in,0,n,(jbyte *)copy);
    int size = 0;
    void *result = frameport(op,copy,n,&size);
    free(copy);
    jbyteArray out = (*env)->NewByteArray(env,size);
    if (out && size) (*env)->SetByteArrayRegion(env,out,0,size,result);
    free(result);
    return out;
}
