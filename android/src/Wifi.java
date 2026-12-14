package app.frameport;

import android.net.*;
import android.net.wifi.WifiNetworkSpecifier;
import android.net.wifi.WifiInfo;
import android.net.wifi.WifiManager;
import android.content.Intent;
import android.provider.Settings;
import android.os.Build;
import android.os.PowerManager;
import org.json.JSONObject;
import static app.frameport.Main.*;

final class Wifi {
    private final ConnectivityManager manager;
    private final PowerManager power;
    private ConnectivityManager.NetworkCallback request;
    private volatile Network camera;
    private final Main app;
    private final WifiManager wifi;
    private WifiManager.WifiLock performance;
    private volatile String performanceStatus="off";
    private long heldSince;
    private volatile String beforeJoin="unknown";
    private long prepared;
    private boolean inSettings,paused;
    private JSONObject pendingReturn;
    private String setup="no other Wi-Fi";
    private final Runnable endWarmup=()->performance(false);

    Wifi(Main app){
        this.app=app;
        wifi=app.getApplicationContext().getSystemService(WifiManager.class);
        manager=app.getSystemService(ConnectivityManager.class);
        power=app.getSystemService(PowerManager.class);
    }

    // Snapshot only visible, associated Wi-Fi networks. A non-default
    // camera route alone does not indicate another Wi-Fi connection.
    int otherConnections(){return others(camera);}
    private int others(Network exclude){return others(exclude,null);}
    private int others(Network exclude,StringBuilder frequencies){
        try{
            int count=0;
            for(Network n:manager.getAllNetworks()){
                if(n.equals(exclude))continue;
                NetworkCapabilities c=manager.getNetworkCapabilities(n);
                if(c!=null&&c.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
                        &&c.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                        &&manager.getLinkProperties(n)!=null){
                    count++;
                    // Only log channel frequencies. Never include addresses or SSIDs.
                    if(frequencies!=null&&c.getTransportInfo() instanceof WifiInfo){
                        int mhz=((WifiInfo)c.getTransportInfo()).getFrequency();
                        if(mhz>0)frequencies.append(" · other Wi-Fi ").append(mhz).append(" MHz");
                    }
                }
            }
            return count;
        }catch(RuntimeException e){return -1;}
    }
    private static String count(int n){return n<0?"unknown":String.valueOf(n);}

    // One settings handoff per Bluetooth session. Returning via Recents
    // also resumes setup, without relying on a Settings activity result.
    void prepare(long session){
        if(session==0||prepared==session)return;
        prepared=session;
        setup="no other Wi-Fi";
        if(otherConnections()<=0)return;
        try{
            app.startActivity(new Intent(Settings.ACTION_WIFI_SETTINGS));
            inSettings=true;
            paused=false;
            setup="Wi-Fi settings opened";
        }catch(RuntimeException e){
            setup="Wi-Fi settings unavailable · using automatic join";
        }
    }
    void awaitReturn(JSONObject q){
        if(prepared!=q.optLong("Session")){fail(q,"Fast connect was stopped.");return;}
        if(inSettings){pendingReturn=q;return;}
        reply(q,"Text",setup+" · other Wi-Fi "+count(otherConnections()));
    }
    void onPause(){
        if(inSettings)paused=true;
    }
    void onResume(){
        if(!paused)return;
        paused=false;
        inSettings=false;
        JSONObject q=pendingReturn;
        pendingReturn=null;
        if(q!=null)awaitReturn(q);
    }
    void cancelSetup(long session){
        if(session!=prepared)return;
        if(pendingReturn!=null)fail(pendingReturn,"Fast connect was stopped.");
        pendingReturn=null;
        inSettings=paused=false;
        prepared=0;
    }
    // Start the request before the first thumbnail. The import takes
    // ownership if it starts during this short window.
    private void warmup(){
        performance(true);
        ui.postDelayed(endWarmup,45000);
    }

    // Android can ignore low latency requests, especially on a secondary
    // interface. Report the request separately from measured throughput.
    void performance(boolean on){
        ui.removeCallbacks(endWarmup);
        if(!on){
            try{if(performance!=null&&performance.isHeld())performance.release();}
            catch(RuntimeException ignored){}
            heldSince=0;
            performanceStatus="off";
            return;
        }
        try{
            if(performance==null){
                performance=wifi.createWifiLock(WifiManager.WIFI_MODE_FULL_LOW_LATENCY,"Frameport:Import");
                performance.setReferenceCounted(false);
            }
            if(!performance.isHeld()){
                performance.acquire();
                heldSince=android.os.SystemClock.elapsedRealtime();
            }
            performanceStatus=performance.isHeld()?"held":"unavailable";
        }catch(RuntimeException e){performanceStatus="unavailable";}
    }

    // Inspect the same Network used by android_setsocknetwork. The default
    // route can still be cellular, a VPN or the phone's normal Wi-Fi.
    void sample(JSONObject q){
        Network n=Network.fromNetworkHandle(q.optLong("Network"));
        boolean automatic=n.equals(camera);
        String before=automatic?beforeJoin:"manual";
        String lock=performanceStatus+(heldSince==0?"":" for "+(android.os.SystemClock.elapsedRealtime()-heldSince)+" ms");
        workers.execute(()->{
            StringBuilder s=new StringBuilder("API ").append(Build.VERSION.SDK_INT);
            s.append(automatic?" · automatic":" · manual");
            try{
                s.append(" · power saver ").append(power.isPowerSaveMode()?"on":"off");
                s.append(" · screen ").append(power.isInteractive()?"on":"off");
                NetworkCapabilities caps=manager.getNetworkCapabilities(n);
                if(caps==null||!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)){
                    reply(q,"Text",s.append(" · camera Wi-Fi unavailable").toString());
                    return;
                }
                s.append(n.equals(manager.getActiveNetwork())?" · default route":" · dedicated route");
                StringBuilder frequencies=new StringBuilder();
                int other=others(n,frequencies);
                s.append(" · other Wi-Fi before join ").append(before)
                    .append(" · other Wi-Fi now ").append(count(other)).append(frequencies)
                    .append(" · low-latency lock ").append(lock);
                LinkProperties props=manager.getLinkProperties(n);
                if(props!=null&&props.getMtu()>0)s.append(" · MTU ").append(props.getMtu());
                int dbm=caps.getSignalStrength();
                if(caps.getTransportInfo() instanceof WifiInfo){
                    WifiInfo w=(WifiInfo)caps.getTransportInfo();
                    if(w.getRssi()>-127&&w.getRssi()<0)dbm=w.getRssi();
                    if(w.getFrequency()>0)s.append(" · camera ").append(w.getFrequency()).append(" MHz");
                    if(Build.VERSION.SDK_INT>=30&&w.getWifiStandard()>0)s.append(" · Wi-Fi standard code ").append(w.getWifiStandard());
                    if(w.getRxLinkSpeedMbps()>0)s.append(" · RX link ").append(w.getRxLinkSpeedMbps()).append(" Mbps");
                    if(w.getTxLinkSpeedMbps()>0)s.append(" · TX link ").append(w.getTxLinkSpeedMbps()).append(" Mbps");
                    if(w.getRxLinkSpeedMbps()<=0&&w.getTxLinkSpeedMbps()<=0&&w.getLinkSpeed()>0)
                        s.append(" · link ").append(w.getLinkSpeed()).append(" Mbps");
                }else s.append(" · Wi-Fi link details unavailable");
                if(dbm<0&&dbm>-127)s.append(" · RSSI ").append(dbm).append(" dBm");
                else s.append(" · RSSI unavailable");
            }catch(RuntimeException ignored){s.append(" · link metrics unavailable");}
            reply(q,"Text",s.toString());
        });
    }

    void release(){
        cancelSetup(prepared);
        performance(false);
        if(request!=null){
            try{manager.unregisterNetworkCallback(request);}catch(IllegalArgumentException ignored){}
        }
        request=null;
        camera=null;
    }
    void join(JSONObject q){
        release();
        beforeJoin=count(others(null));
        WifiNetworkSpecifier.Builder spec=new WifiNetworkSpecifier.Builder().setSsid(q.optString("Text"));
        String key=q.optString("Key");
        if(!key.isEmpty())spec.setWpa2Passphrase(key);
        NetworkRequest r=new NetworkRequest.Builder()
            .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
            .removeCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .setNetworkSpecifier(spec.build()).build();
        request=new ConnectivityManager.NetworkCallback(){
            @Override public void onAvailable(Network n){
                if(this!=request||camera!=null)return;
                camera=n;
                warmup();
                reply(q,"Network",n.getNetworkHandle(),"Text","Other Wi-Fi before join "+beforeJoin+" · at join "+count(others(n)));
            }
            @Override public void onLost(Network n){
                if(this!=request||!n.equals(camera))return;
                release();
                send(fields("Key","networkLost","Network",n.getNetworkHandle()));
            }
            @Override public void onUnavailable(){
                if(this!=request)return;
                request=null;
                fail(q,"Couldn’t join the X-E5. Check Wi-Fi and approve the Android connection prompt, or join manually.");
            }
        };
        manager.requestNetwork(r,request,ui,55000);
    }
    void route(JSONObject q){
        // Only return a local Wi-Fi route, never cellular or a VPN.
        String host=q.optString("Text");
        if(host.matches("[0-9.]{7,15}"))try{
            java.net.InetAddress ip=java.net.InetAddress.getByName(host);
            for(Network n:manager.getAllNetworks()){
                NetworkCapabilities caps=manager.getNetworkCapabilities(n);
                LinkProperties p=manager.getLinkProperties(n);
                if(caps==null||!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)||!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)||p==null)continue;
                for(RouteInfo route:p.getRoutes())if(!route.isDefaultRoute()&&route.matches(ip)){
                    reply(q,"Network",n.getNetworkHandle());return;
                }
            }
        }catch(Exception ignored){}
        fail(q,"No local camera Wi-Fi route.");
    }
}
