package app.frameport;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Calendar;
import java.util.TimeZone;
import java.util.Locale;

// Pure helpers shared by the Android service and host tests.
final class Geo {
    static boolean valid(int seconds){
        switch(seconds){
            case 0:case 5:case 10:case 15:case 30:case 60:case 120:case 300:return true;
            default:return false;
        }
    }
    static int interval(int fixed,double speed){
        if(!valid(fixed))throw new IllegalArgumentException();
        if(fixed!=0)return fixed;
        if(!Double.isFinite(speed)||speed<0)return 30;
        return speed<0.5?120:speed<2.5?30:speed<8?15:5;
    }
    static double estimatedSpeed(double distance,double error,double elapsed){
        if(elapsed<1)return -1;
        return distance<=error?0:distance/elapsed;
    }
    static boolean due(long last,long now,int seconds){
        return last<0||now-last>=seconds*1000L;
    }
    // Temporary camera test only. Never install a mock provider on the phone.
    static byte[] testPacket(int sample,long utc){
        if(sample==0)return packet(48.85837,2.29448,0,0,utc);
        if(sample==1)return packet(51.50073,-0.12463,0,0,utc);
        throw new IllegalArgumentException();
    }
    static byte[] packet(double lat,double lon,double altitude,double speed,long utc){
        if(!Double.isFinite(lat)||!Double.isFinite(lon)||Math.abs(lat)>90||Math.abs(lon)>180)
            throw new IllegalArgumentException();
        Calendar c=Calendar.getInstance(TimeZone.getTimeZone("UTC"),Locale.ROOT);
        c.setTimeInMillis(utc);
        return ByteBuffer.allocate(23).order(ByteOrder.LITTLE_ENDIAN)
            .putInt((int)Math.round(lat*1e7)).putInt((int)Math.round(lon*1e7))
            .putInt((int)Math.round(altitude)).putInt((int)Math.round(Math.max(speed,0)*100))
            .putShort((short)c.get(Calendar.YEAR)).put((byte)(c.get(Calendar.MONTH)+1))
            .put((byte)c.get(Calendar.DAY_OF_MONTH)).put((byte)c.get(Calendar.HOUR_OF_DAY))
            .put((byte)c.get(Calendar.MINUTE)).put((byte)c.get(Calendar.SECOND)).array();
    }
}
