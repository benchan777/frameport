package app.frameport;

import android.net.*;
import android.net.wifi.WifiNetworkSpecifier;
import org.json.JSONObject;
import static app.frameport.Main.*;

final class Wifi {
    private final ConnectivityManager manager;
    private ConnectivityManager.NetworkCallback request;
    private Network camera;

    Wifi(Main app){manager=app.getSystemService(ConnectivityManager.class);}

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
