package app.frameport;

public final class GeoTest {
    private static void check(boolean ok){if(!ok)throw new AssertionError();}
    public static void main(String[] args){
        check(Geo.retryDelay(false,3)==7000&&Geo.retryDelay(false,4)==-1);
        check(Geo.retryDelay(true,1)==7000&&Geo.retryDelay(true,2)==14000);
        check(Geo.retryDelay(true,4)==56000&&Geo.retryDelay(true,10000)==60000);
        for(int fixed:new int[]{5,10,15,30,60,120,300}){
            check(Geo.interval(fixed,0)==fixed&&Geo.interval(fixed,35)==fixed);
            check(Geo.due(-1,1,fixed)&&!Geo.due(1000,999+fixed*1000,fixed)&&Geo.due(1000,1000+fixed*1000,fixed));
        }
        check(!Geo.valid(-1)&&!Geo.valid(1)&&!Geo.valid(600));
        check(Geo.interval(0,-1)==30&&Geo.interval(0,0)==120&&Geo.interval(0,1.2)==30);
        check(Geo.interval(0,3)==15&&Geo.interval(0,10)==5);
        check(Geo.estimatedSpeed(5,10,5)==0&&Geo.estimatedSpeed(100,10,5)==20);
        // 2024-01-01 00:00:00 UTC, signed coordinates, altitude and speed.
        StringBuilder hex=new StringBuilder();
        for(byte b:Geo.packet(1.0,-1.0,-15,2.5,1704067200000L))hex.append(String.format("%02x",b&255));
        check(hex.toString().equals("80969800806967fff1fffffffa000000e8070101000000"));
        System.out.println("Location packet, interval and movement tests passed");
    }
}
