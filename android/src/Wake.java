package app.frameport;

// ScanRecord removes the two-byte Fujifilm company identifier.
final class Wake {
    static final long LINK_MS=6500, SCAN_MS=8000, MIN_WAKE_MS=7000;
    static long remainingMs(long elapsedMs){
        return Math.max(0L,MIN_WAKE_MS-elapsedMs);
    }
    static boolean off(boolean red,byte[] payload){
        int flag=red?6:5;
        return payload!=null && payload.length>flag && payload[0]==(red?1:2) && (payload[flag]&1)==0;
    }
    static final String RED="804DAA8E-FFEB-4AB3-8E75-6EDD7303208D";
    static final String BOOT="731893F9-744E-4899-B7E3-174106FF2B82";
    static final String INFO="A9D2B304-E8D6-4902-8336-352B772D7597";
    static final String LEGACY="117C4142-EDD4-4C77-8696-DD18EEBB770A";
    static String label(String id){
        if(RED.equals(id)||BOOT.equals(id)||INFO.equals(id)||LEGACY.equals(id))return id.substring(0,4);
        return "other";
    }
    static int rank(String id, int flags){
        return (flags&2)==0?0:RED.equals(id)?3:BOOT.equals(id)?2:1;
    }

    // Also inspect the length-delimited advertising structures. Do not
    // assume a fixed offset or expose addresses, names or manufacturer bytes.
    static final class Record {
        String service="",info="",source="none";
        boolean malformed, conflict;
        byte[] data;
        int bytes;
        // Match the normal six-byte Fujifilm record seen after X-E5 startup.
        boolean normalAfter(String target,String address,long since,long stamp){
            return !target.isEmpty()&&target.equalsIgnoreCase(address)&&stamp>=since
                &&service.isEmpty()&&!malformed&&!conflict&&data!=null&&data.length==6;
        }
        void service(String id,String where){
            if(RED.equals(id)||BOOT.equals(id)){
                if(service.isEmpty()){service=id;source=where;}
                else if(!service.equals(id))conflict=true;
            }else if(INFO.equals(id)||LEGACY.equals(id))info=id;
        }
        void parse(byte[] raw){
            if(raw==null)return;
            bytes=raw.length;
            for(int p=0;p<bytes;){
                int size=raw[p++]&255;
                if(size==0)break;
                int end=p+size;
                if(end>bytes){malformed=true;break;}
                int type=raw[p++]&255;
                if(type==6||type==7||type==0x21){
                    if(end-p<16||(type!=0x21&&(end-p)%16!=0)){malformed=true;break;}
                    while(p+16<=end){
                        java.nio.ByteBuffer b=java.nio.ByteBuffer.wrap(raw,p,16).order(java.nio.ByteOrder.LITTLE_ENDIAN);
                        long lo=b.getLong(),hi=b.getLong();
                        service(new java.util.UUID(hi,lo).toString().toUpperCase(java.util.Locale.ROOT),
                            type==0x21?"service data":"raw list");
                        if(type==0x21)break;
                        p+=16;
                    }
                }else if(type==255&&end-p>=2&&(raw[p]&255)==216&&raw[p+1]==4){
                    byte[] value=java.util.Arrays.copyOfRange(raw,p+2,end);
                    if(data!=null&&!java.util.Arrays.equals(data,value))conflict=true;
                    else data=value;
                }
                p=end;
            }
        }
        String galleryPath(){
            if(!valid())return "";
            return off(RED.equals(service),data)?"startup":"sleep";
        }
        boolean valid(){
            boolean red=RED.equals(service);
            return !service.isEmpty()&&!conflict&&!malformed&&data!=null&&data.length>=(red?7:6)&&data[0]==(red?1:2);
        }
        String verdict(){
            if(conflict)return "conflicting fields";
            if(malformed)return "truncated record";
            if(service.isEmpty()){
                if(data!=null&&data.length==7&&data[0]==1)return "possible startup payload without service";
                return info.isEmpty()?"no startup service":"camera information";
            }
            if(data==null||data.length==0)return "missing manufacturer data";
            if(data[0]!=(RED.equals(service)?1:2))return "unexpected marker";
            if(!valid())return "short manufacturer data";
            return off(RED.equals(service),data)?"switch OFF":"switch ON";
        }
        String summary(){
            return "service "+(service.isEmpty()?(info.isEmpty()?"unrecognized":label(info)):label(service))+
                " · "+source+" · record "+bytes+" B · Fujifilm "+(data==null?"absent":data.length+" B")+" · "+verdict();
        }
    }
    static final class Counts {
        int callbacks,stale,otherStartup,paired,missing,invalid,on,off;
        void matched(Record r){
            paired++;
            if(r.service.isEmpty())missing++;
            else if(!r.valid())invalid++;
            else if(off(RED.equals(r.service),r.data))off++;
            else on++;
        }
        String summary(){
            return "Scan callbacks "+callbacks+" · stale "+stale+" · paired address "+paired+
                " · startup service at other addresses "+otherStartup+
                "\nPaired records · no startup service "+missing+" · incomplete or invalid "+invalid+
                " · switch ON "+on+" · switch OFF "+off;
        }
    }
}
