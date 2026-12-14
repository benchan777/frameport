package app.frameport;

// ScanRecord removes the two-byte Fujifilm company identifier.
final class Wake {
    static boolean off(boolean red,byte[] payload){
        int flag=red?6:5;
        return payload!=null && payload.length>flag && payload[0]==(red?1:2) && (payload[flag]&1)==0;
    }
}
