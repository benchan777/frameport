package app.frameport;

public final class WakeTest {
    public static void main(String[] args){
        Wake.Record ad=new Wake.Record();
        ad.data=new byte[6];
        if(!ad.normalAfter("aa","AA",100,101)||ad.normalAfter("aa","bb",100,101)
                ||ad.normalAfter("aa","aa",100,99))throw new AssertionError("wrong target or stale");
        ad.service=Wake.RED;
        if(ad.normalAfter("aa","aa",100,101))throw new AssertionError("startup");
        ad.service="";
        ad.data=new byte[7];
        if(ad.normalAfter("aa","aa",100,101))throw new AssertionError("unexpected record");
        for(boolean red:new boolean[]{true,false}){
            byte[] data=new byte[red?7:6];
            if(Wake.off(red,null)||Wake.off(red,data))throw new AssertionError("missing marker");
            data[0]=(byte)(red?1:2);
            if(!Wake.off(red,data)||Wake.off(!red,data))throw new AssertionError("wrong service");
            data[data.length-1]=1;
            if(Wake.off(red,data))throw new AssertionError("switch on");
            if(Wake.off(red,new byte[]{data[0]}))throw new AssertionError("short");
        }
    }
}
