package app.frameport;

import android.net.*;
import android.net.wifi.WifiNetworkSpecifier;
import android.net.wifi.WifiInfo;
import android.os.Build;
import android.os.PowerManager;
import org.json.JSONObject;
import static app.frameport.Main.*;

final class Wifi {
    private final ConnectivityManager manager;
    private final PowerManager power;
    private ConnectivityManager.NetworkCallback request;
    private Network camera;

    Wifi(Main app){
        manager=app.getSystemService(ConnectivityManager.class);
        power=app.getSystemService(PowerManager.class);
    }

    // Inspect the same Network used by android_setsocknetwork. The default
    // route can still be cellular, a VPN or the phone's normal Wi-Fi.
    void sample(JSONObject q){
        Network n=Network.fromNetworkHandle(q.optLong("Network"));
        boolean automatic=n.equals(camera);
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
                LinkProperties props=manager.getLinkProperties(n);
                if(props!=null&&props.getMtu()>0)s.append(" · MTU ").append(props.getMtu());
                int dbm=caps.getSignalStrength();
                if(caps.getTransportInfo() instanceof WifiInfo){
                    WifiInfo w=(WifiInfo)caps.getTransportInfo();
                    if(w.getRssi()>-127&&w.getRssi()<0)dbm=w.getRssi();
                    if(w.getFrequency()>0)s.append(" · ").append(w.getFrequency()).append(" MHz");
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
        if(request!=null){
            try{manager.unregisterNetworkCallback(request);}catch(IllegalArgumentException ignored){}
        }
        request=null;
        camera=null;
    }
    void join(JSONObject q){
        release();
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
                reply(q,"Network",n.getNetworkHandle());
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
