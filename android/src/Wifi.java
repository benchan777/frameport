package app.frameport;

import android.net.*;
import android.net.wifi.WifiNetworkSpecifier;
import android.net.wifi.WifiNetworkSuggestion;
import java.util.ArrayList;
import java.util.HashSet;
import android.net.wifi.WifiInfo;
import android.net.wifi.WifiManager;
import android.content.Intent;
import android.provider.Settings;
import android.os.Build;
import android.os.SystemClock;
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
    private int saveCode=7400;
    private boolean resumed,baseline,assisted,existing;
    private String target="",screen="",reason="";
    private long started;
    private Network requested;
    private Runnable poll;
    private int boot(){
        try{return Settings.Global.getInt(app.getContentResolver(),Settings.Global.BOOT_COUNT,-1);}
        catch(RuntimeException e){return -1;}
    }
    // A handle is specific to the live Android network. Only remember it
    // after the camera protocol has identified the X-E5. No SSID or key.
    void remember(long handle){
        if(handle==0||!savedRoute||camera==null||camera.getNetworkHandle()!=handle)return;
        app.prefs.edit().putLong("verifiedRoute",handle).putInt("verifiedBoot",boot())
            .putLong("verifiedAt",SystemClock.elapsedRealtime()).apply();
    }
    private boolean verified(Network n){
        long saved=app.prefs.getLong("verifiedRoute",0);
        return saved==n.getNetworkHandle()&&SavedJoin.recent(n.getNetworkHandle(),saved,
            boot(),app.prefs.getInt("verifiedBoot",-1),
            SystemClock.elapsedRealtime()-app.prefs.getLong("verifiedAt",0));
    }
    private void snapshot(){
        if(baseline)return;
        try{
            for(Network n:manager.getAllNetworks())previous.add(n);
            baseline=true;
        }catch(RuntimeException ignored){}
    }
    private boolean savedRoute;
    // 0.36 had two independent opt-ins. Use one new preference so both
    // upgrades and fresh installs default to Android Save on Android 11+.
    boolean useSave(){
        return Build.VERSION.SDK_INT>=30 && !app.prefs.getBoolean("originalWifi",false);
    }
    private JSONObject saving;
    private final HashSet<Network> previous=new HashSet<>();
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
        if(useSave()){
            snapshot(); // Before Bluetooth starts the access point.
            setup="Android Save dialog selected";
            return;
        }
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
        resumed=false;
        if(inSettings)paused=true;
    }
    void onResume(){
        resumed=true;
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

    private static int rssi(NetworkCapabilities caps){
        if(caps.getTransportInfo() instanceof WifiInfo){
            int value=((WifiInfo)caps.getTransportInfo()).getRssi();
            if(value>-127&&value<0)return value;
        }
        int value=caps.getSignalStrength();
        return value>-127&&value<0?value:0;
    }

    // Read the existing camera connection without requesting a network
    // or a scan. Never fall back to the phone's default connection.
    void signal(JSONObject q){
        final long handle=q.optLong("Network");
        workers.execute(()->{
            try{
                NetworkCapabilities caps=manager.getNetworkCapabilities(Network.fromNetworkHandle(handle));
                if(caps!=null&&caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)){
                    int dbm=rssi(caps);
                    if(dbm!=0){
                        String detail="RSSI "+dbm+" dBm";
                        if(caps.getTransportInfo() instanceof WifiInfo){
                            WifiInfo info=(WifiInfo)caps.getTransportInfo();
                            if(info.getFrequency()>0)detail+=" · "+info.getFrequency()+" MHz";
                            if(info.getRxLinkSpeedMbps()>0)detail+=" · RX "+info.getRxLinkSpeedMbps()+" Mbps";
                        }
                        reply(q,"DBM",dbm,"Text",detail);
                        return;
                    }
                }
            }catch(RuntimeException ignored){}
            reply(q);
        });
    }

    // Inspect the same Network used by android_setsocknetwork. The default
    // route can still be cellular, a VPN or the phone's normal Wi-Fi.
    void sample(JSONObject q){
        Network n=Network.fromNetworkHandle(q.optLong("Network"));
        boolean automatic=n.equals(camera);
        boolean saved=automatic&&savedRoute;
        String before=automatic?beforeJoin:"manual";
        String lock=performanceStatus+(heldSince==0?"":" for "+(android.os.SystemClock.elapsedRealtime()-heldSince)+" ms");
        workers.execute(()->{
            StringBuilder s=new StringBuilder("API ").append(Build.VERSION.SDK_INT);
            s.append(saved?" · Android saved network":automatic?" · automatic":" · manual");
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
                int dbm=rssi(caps);
                if(caps.getTransportInfo() instanceof WifiInfo){
                    WifiInfo w=(WifiInfo)caps.getTransportInfo();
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

    void stopPending(){
        if(saving!=null)release();
    }
    void release(){
        previous.clear();
        baseline=false;
        target="";
        clearRequest();
    }
    private void clearRequest(){
        cancelSetup(prepared);
        if(saving!=null)fail(saving,"Camera Wi-Fi setup canceled.");
        saving=null;
        savedRoute=false;
        if(poll!=null)ui.removeCallbacks(poll);
        poll=null;
        assisted=existing=false;
        requested=null;
        screen=reason="";
        performance(false);
        if(request!=null){
            try{manager.unregisterNetworkCallback(request);}catch(IllegalArgumentException ignored){}
        }
        request=null;
        camera=null;
    }
    // Android 11+ lets the user save one normal network. Unlike an
    // app-only request, this can switch the primary connection. Saving
    // alone is never taken as evidence that the switch actually happened.
    private void saveNetwork(JSONObject q){
        try{
            WifiNetworkSuggestion.Builder spec=new WifiNetworkSuggestion.Builder().setSsid(q.optString("Text"));
            if(!q.optString("Key").isEmpty())spec.setWpa2Passphrase(q.optString("Key"));
            ArrayList<WifiNetworkSuggestion> list=new ArrayList<>();
            list.add(spec.build());
            saveCode=saveCode==7999?7400:saveCode+1;
            app.startActivityForResult(new Intent(Settings.ACTION_WIFI_ADD_NETWORKS)
                .putParcelableArrayListExtra(Settings.EXTRA_WIFI_NETWORK_LIST,list),saveCode);
        }catch(RuntimeException e){
            saving=null;
            reply(q,"Key","saved","Error","Android’s Save dialog is unavailable. Choose the X-E5 in Wi-Fi settings.");
        }
    }
    void saveResult(int code,int result,Intent data){
        JSONObject q=saving;
        if(code!=saveCode||q==null||poll!=null)return;
        ArrayList<Integer> codes=data==null?null:data.getIntegerArrayListExtra(Settings.EXTRA_WIFI_NETWORK_RESULT_LIST);
        if(result!=android.app.Activity.RESULT_OK||codes==null||codes.size()!=1||
           (codes.get(0)!=Settings.ADD_WIFI_RESULT_SUCCESS&&codes.get(0)!=Settings.ADD_WIFI_RESULT_ALREADY_EXISTS)){
            saving=null;
            reply(q,"Key","saved","Text","Android Save · canceled or declined","Error","Camera Wi-Fi wasn’t saved. Choose the X-E5 in Wi-Fi settings to continue.");
            return;
        }
        existing=codes.get(0)==Settings.ADD_WIFI_RESULT_ALREADY_EXISTS;
        screen=(existing?"already saved":"newly saved")+joinTime();
        started=SystemClock.elapsedRealtime();
        poll=()->checkSaved(q);
        checkSaved(q);
    }

    boolean showPanel(){
        if(!resumed)return false;
        try{app.startActivity(new Intent(Settings.Panel.ACTION_WIFI));return true;}
        catch(RuntimeException ignored){
            try{app.startActivity(new Intent(Settings.ACTION_WIFI_SETTINGS));return true;}
            catch(RuntimeException unavailable){return false;}
        }
    }

    private Network candidate(String host,boolean explicit){
        Network n=localRoute(host);
        reason="no local route";
        if(n==null)return null;
        try{
            NetworkCapabilities c=manager.getNetworkCapabilities(n);
            if(c==null)return null;
            boolean validated=c.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED);
            String ssid=c.getTransportInfo() instanceof WifiInfo?((WifiInfo)c.getTransportInfo()).getSSID():null;
            String match=SavedJoin.identify(ssid,target,validated,verified(n),baseline&&!previous.contains(n),explicit);
            if(match==null){
                reason=validated?"internet Wi-Fi":"unconfirmed route";
                return null;
            }
            reason=match;
            return n;
        }catch(RuntimeException ignored){return null;}
    }
    private void connected(JSONObject q,Network n){
        saving=null;
        poll=null;
        savedRoute=true;
        camera=n;
        warmup();
        reply(q,"Network",n.getNetworkHandle(),"Text","Android Save · "+screen+" · "+reason+joinTime()+" · other Wi-Fi 0");
    }
    private void manual(JSONObject q,String detail){
        if(q!=saving)return;
        saving=null;
        poll=null;
        if(request!=null){
            try{manager.unregisterNetworkCallback(request);}catch(IllegalArgumentException ignored){}
            request=null;
        }
        requested=null;
        reply(q,"Key","saved","Text","Android Save · "+screen+" · "+detail+joinTime(),
            "Error","Select the X-E5 in Wi-Fi settings, then return to Frameport.");
    }
    private void checkSaved(JSONObject q){
        if(saving!=q)return;
        Network n=candidate(q.optString("Host"),false);
        if(request!=null){
            // The exact-SSID request may be the first time Android exposes
            // this network. Require its callback AND a usable local route.
            if(requested==null||!requested.equals(n))n=null;
            else reason="requested route";
        }
        int other=others(n);
        if(request!=null&&requested!=null&&others(requested)>0){
            manual(q,"another Wi-Fi became active");
            return;
        }
        long elapsed=SystemClock.elapsedRealtime()-started;
        switch(SavedJoin.next(n!=null,other,existing,assisted,elapsed)){
            case CONNECT:
                connected(q,n);
                return;
            case REQUEST:
                // No Wi-Fi is active. Target only the paired X-E5, once.
                assisted=true;
                screen+=" · direct request"+joinTime();
                try{requestCamera(q,true);}
                catch(RuntimeException e){manual(q,"request unavailable");return;}
                break;
            case PANEL:
                if(!resumed)break;
                assisted=true;
                screen+=(showPanel()?" · Wi-Fi panel":" · panel unavailable")+joinTime();
                break;
            case MANUAL:
                manual(q,reason+" · other Wi-Fi "+count(other));
                return;
            default:break;
        }
        if(saving==q)ui.postDelayed(poll,300);
    }
    private long joinStart;
    private String joinTime(){return " at "+(SystemClock.elapsedRealtime()-joinStart)+" ms";}

    void join(JSONObject q){
        joinStart=SystemClock.elapsedRealtime();
        clearRequest();
        beforeJoin=count(others(null));
        if(useSave()){
            snapshot();
            target=q.optString("Text");
            saving=q;
            screen="before dialog";
            Network n=candidate(q.optString("Host"),false);
            if(n!=null&&others(n)==0){connected(q,n);return;}
            saveNetwork(q);
            return;
        }
        previous.clear();
        baseline=false;
        target="";
        requestCamera(q,false);
    }
    private void requestCamera(JSONObject q,boolean single){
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
                if(single){if(saving==q)requested=n;return;}
                camera=n;
                warmup();
                reply(q,"Network",n.getNetworkHandle(),"Text","Other Wi-Fi before join "+beforeJoin+" · at join "+count(others(n)));
            }
            @Override public void onLost(Network n){
                if(this!=request)return;
                if(single&&saving==q&&n.equals(requested)){manual(q,"request lost");return;}
                if(!n.equals(camera))return;
                release();
                send(fields("Key","networkLost","Network",n.getNetworkHandle()));
            }
            @Override public void onUnavailable(){
                if(this!=request)return;
                request=null;
                if(single){manual(q,"request declined or unavailable");return;}
                fail(q,"Couldn’t join the X-E5. Check Wi-Fi and approve the Android connection prompt, or join manually.");
            }
        };
        manager.requestNetwork(r,request,ui,single?12500:55000);
    }
    private Network localRoute(String host){
        // Only return a local Wi-Fi route, never cellular or a VPN.
        if(host.matches("[0-9.]{7,15}"))try{
            java.net.InetAddress ip=java.net.InetAddress.getByName(host);
            for(Network n:manager.getAllNetworks()){
                NetworkCapabilities caps=manager.getNetworkCapabilities(n);
                LinkProperties p=manager.getLinkProperties(n);
                if(caps==null||!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)||!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)||p==null)continue;
                for(RouteInfo route:p.getRoutes())if(!route.isDefaultRoute()&&route.matches(ip)){
                    return n;
                }
            }
        }catch(Exception ignored){}
        return null;
    }
    void route(JSONObject q){
        boolean saved=!target.isEmpty();
        Network n=saved?candidate(q.optString("Text"),"explicit".equals(q.optString("Key"))):localRoute(q.optString("Text"));
        if(n==null||(saved&&others(n)!=0)){fail(q,"No local camera Wi-Fi route.");return;}
        if(saved){
            camera=n;
            savedRoute=true;
            warmup();
        }
        reply(q,"Network",n.getNetworkHandle());
    }
}
