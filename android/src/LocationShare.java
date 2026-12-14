package app.frameport;

import android.app.*;
import android.bluetooth.*;
import android.bluetooth.le.*;
import android.content.*;
import android.location.*;
import android.os.*;
import java.util.*;
import java.nio.charset.StandardCharsets;
import static android.os.SystemClock.elapsedRealtime;

// This service owns a separate, mutually exclusive BLE session. No Activity,
// WebView, saved coordinates, Wi-Fi connection or always-on worker is needed.
public final class LocationShare extends Service implements LocationListener {
    private static final String CHANNEL="location", STOP="app.frameport.STOP_LOCATION";
    // Only a system restart of this service can consume this marker.
    // Opening the activity or booting the phone never starts a session.
    private static final String RESUME="geoResumeCamera";
    private static final int ID=420;
    private static final long LIMIT=15*60*1000L;
    private static final UUID CLIENT=UUID.fromString("85B9163E-62D1-49FF-A6F5-054B4630D4A1"),
        CAMERA=UUID.fromString("F557D96B-8284-4667-8793-B971C1DECA2A"),
        APP=UUID.fromString("8B5ECF55-FC6B-40D0-B4C1-76F64E5453C7"),
        FIX=UUID.fromString("0F36EC14-29E5-411A-A1B6-64EE8383F090"),
        ENABLED=UUID.fromString("AAB609C4-94DD-4D89-BC60-665D5090B828");
    private static final byte[] NAME="Frameport\0".getBytes(StandardCharsets.UTF_8);
    private static LocationShare running;
    static boolean active;
    static String message="Off";
    static long synced;
    static int accuracy,interval;
    static boolean background,diagnostics,detect;
    private static final ArrayDeque<String> history=new ArrayDeque<>();
    private static long started;
    static String report(){return String.join("\n",history);}
    static void logging(boolean enabled){
        diagnostics=enabled;
        if(!enabled)history.clear();
    }
    private static void note(String text){
        if(!diagnostics)return;
        if(history.size()>=50)history.removeFirst();
        history.addLast((elapsedRealtime()-started)+" ms  "+text);
    }
    static void stop(Context c,String why){
        active=false;
        if(running!=null)running.end(why);
        else {
            clearRecovery(c);
            c.stopService(new Intent(c,LocationShare.class));
            message=why;
            Main.geoChanged();
        }
    }
    private final Handler h=new Handler(Looper.getMainLooper());
    private final Map<UUID,BluetoothGattCharacteristic> chars=new HashMap<>();
    private BluetoothLeScanner scanner;
    private ScanCallback scan;
    private BluetoothGatt link;
    private LocationManager gps;
    private NotificationManager notifications;
    private String address,stage="";
    private long disconnected,lastSent=-1,fixAt;
    private int fixed,requested,failures;
    private boolean live,ready,ack,watchingRadio;
    private final Runnable resumeScan=this::search;
    private final BroadcastReceiver radio=new BroadcastReceiver(){
        @Override public void onReceive(Context c,Intent i){
            if(!live||!BluetoothAdapter.ACTION_STATE_CHANGED.equals(i.getAction()))return;
            int state=i.getIntExtra(BluetoothAdapter.EXTRA_STATE,-1);
            if(state==BluetoothAdapter.STATE_TURNING_OFF||state==BluetoothAdapter.STATE_OFF){
                release();beginWait();status("Waiting for Bluetooth");
            }else if(state==BluetoothAdapter.STATE_ON&&link==null&&scan==null){
                h.removeCallbacks(resumeScan);search();
            }
        }
    };
    private Location previous,next;
    private final Runnable expiry=()->end("Stopped after 15 minutes without the camera.");
    private final Runnable timeout=()->retry("Timed out during "+stage);
    @Override public IBinder onBind(Intent i){return null;}
    @Override public int onStartCommand(Intent intent,int flags,int id){
        if(intent!=null&&STOP.equals(intent.getAction())){
            stop(this,"Sharing stopped");
            stopSelf();return START_NOT_STICKY;
        }
        if(live)return detect?START_STICKY:START_NOT_STICKY;
        SharedPreferences prefs=getSharedPreferences("Frameport",MODE_PRIVATE);
        address=prefs.getString("paired","");
        boolean restoring=intent==null;
        if(restoring){
            // Static state is lost when Android reclaims the process.
            if(address.isEmpty()||!address.equals(prefs.getString(RESUME,""))){
                clearRecovery(this);
                stopSelf();return START_NOT_STICKY;
            }
            active=detect=true;
        }else if(!active){
            stopSelf();return START_NOT_STICKY;
        }
        running=this;live=true;
        history.clear();started=elapsedRealtime();
        note(restoring?"Restoring auto-detection":"Bluetooth location session started");
        fixed=prefs.getInt("geoInterval",0);
        background=detect||prefs.getBoolean("geoBackground",true);
        synced=0;accuracy=0;interval=fixed==0?30:fixed;
        notifications=getSystemService(NotificationManager.class);
        gps=getSystemService(LocationManager.class);
        try{
            notifications.createNotificationChannel(new NotificationChannel(CHANNEL,"Location sharing",NotificationManager.IMPORTANCE_LOW));
            message="Looking for your X-E5";
            startForeground(ID,notification());
            Main.geoChanged();
            if(!Geo.valid(fixed)||address.isEmpty()){end("Pair the camera first.");return START_NOT_STICKY;}
            if(!detect)clearRecovery(this);
            if(detect){
                if(!restoring&&!prefs.edit().putString(RESUME,address).commit()){
                    end("Could not save auto-detection state. Start again.");return START_NOT_STICKY;
                }
                note("Auto-detection enabled");
                // Protected Bluetooth system broadcast. The Bluetooth stack runs under a separate UID.
                IntentFilter filter=new IntentFilter(BluetoothAdapter.ACTION_STATE_CHANGED);
                if(Build.VERSION.SDK_INT>=33)registerReceiver(radio,filter,Context.RECEIVER_EXPORTED);
                else registerReceiver(radio,filter);
                watchingRadio=true;
            }
            beginWait();search();
        }catch(RuntimeException e){end("Unable to start. Check location and nearby device permissions.");}
        return live&&detect?START_STICKY:START_NOT_STICKY;
    }
    @Override public void onTaskRemoved(Intent root){
        if(live&&detect)note("Removed from Recents · auto-detection continues");
        else if(live)end("Sharing stopped");
        super.onTaskRemoved(root);
    }
    private static void clearRecovery(Context c){
        SharedPreferences prefs=c.getSharedPreferences("Frameport",MODE_PRIVATE);
        // Finish revoking recovery before releasing the foreground service.
        if(prefs.contains(RESUME))prefs.edit().remove(RESUME).commit();
    }
    private Notification notification(){
        int flags=PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT;
        PendingIntent open=PendingIntent.getActivity(this,ID,new Intent(this,Main.class),flags);
        PendingIntent stop=PendingIntent.getService(this,ID,new Intent(this,LocationShare.class).setAction(STOP),flags);
        String detail=message;
        if(ready&&synced>0)detail+=" · ±"+accuracy+" m · "+interval+" s";
        Notification.Builder b=new Notification.Builder(this,CHANNEL)
            .setSmallIcon(android.R.drawable.ic_menu_mylocation).setContentTitle("Frameport · Location sharing")
            .setContentText(detail).setContentIntent(open).setOnlyAlertOnce(true).setOngoing(true)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .addAction(new Notification.Action.Builder((android.graphics.drawable.Icon)null,"Stop",stop).build());
        if(synced>0)b.setWhen(synced).setShowWhen(true);
        return b.build();
    }
    private void status(String s){
        if(!live)return;
        note(s);message=s;
        Main.geoChanged();
        try{notifications.notify(ID,notification());}catch(RuntimeException ignored){}
    }
    private void end(String why){
        if(!live)return;
        clearRecovery(this);
        live=false;active=false;detect=false;running=null;
        if(watchingRadio){unregisterReceiver(radio);watchingRadio=false;}
        h.removeCallbacksAndMessages(null);
        release();
        stopForeground(STOP_FOREGROUND_REMOVE);
        note(why);message=why;synced=0;accuracy=0;
        Main.geoChanged();
        stopSelf();
    }
    @Override public void onDestroy(){end("Sharing stopped");super.onDestroy();}
    private void stopScan(){
        ScanCallback old=scan;scan=null;
        if(old!=null)try{scanner.stopScan(old);}catch(RuntimeException ignored){}
    }
    private void release(){
        h.removeCallbacks(timeout);
        h.removeCallbacks(resumeScan);
        stopScan();
        synced=0;accuracy=0;interval=fixed==0?30:fixed;
        ready=false;requested=0;previous=next=null;lastSent=-1;
        try{gps.removeUpdates(this);}catch(RuntimeException ignored){}
        BluetoothGatt old=link;link=null;chars.clear();
        if(old!=null){
            try{old.disconnect();}catch(RuntimeException ignored){}
            try{old.close();}catch(RuntimeException ignored){}
        }
    }
    private void beginWait(){
        if(disconnected!=0)return;
        disconnected=elapsedRealtime();
        if(!detect)h.postDelayed(expiry,LIMIT);
    }
    private void retry(String reason){
        if(!live)return;
        release();beginWait();
        long delay=Geo.retryDelay(detect,++failures);
        if(delay<0){end(reason+". Check camera settings and start again.");return;}
        status(reason+" · retrying");
        h.postDelayed(resumeScan,delay);
    }
    private void search(){
        if(!live)return;
        if(!detect&&elapsedRealtime()-disconnected>=LIMIT){expiry.run();return;}
        try{
            BluetoothAdapter a=getSystemService(BluetoothManager.class).getAdapter();
            if(detect&&a!=null&&!a.isEnabled()){status("Waiting for Bluetooth");return;}
            if(a==null||!a.isEnabled()){end("Turn on Bluetooth and start again.");return;}
            if(a.getRemoteDevice(address).getBondState()!=BluetoothDevice.BOND_BONDED){
                end("Pair your X-E5 in Frameport first.");return;
            }
            scanner=a.getBluetoothLeScanner();
            if(scanner==null){retry("Bluetooth scan unavailable");return;}
            final long since=SystemClock.elapsedRealtimeNanos();
            scan=new ScanCallback(){
                @Override public void onScanFailed(int error){if(scan==this)retry("Bluetooth scan error "+error);}
                @Override public void onScanResult(int type,ScanResult r){
                    if(scan!=this||!live)return;
                    if(!detect&&elapsedRealtime()-disconnected>=LIMIT){expiry.run();return;}
                    try{
                        if(!Ble.inspect(r.getScanRecord()).normalAfter(address,r.getDevice().getAddress(),since,r.getTimestampNanos()))return;
                        if(r.getDevice().getBondState()!=BluetoothDevice.BOND_BONDED){end("Pair the camera again.");return;}
                        stopScan();status("Connecting to X-E5");waitFor("connection");
                        link=r.getDevice().connectGatt(LocationShare.this,false,events,BluetoothDevice.TRANSPORT_LE,BluetoothDevice.PHY_LE_1M_MASK,h);
                        if(link==null)retry("Connection unavailable");
                    }catch(RuntimeException e){end("Check nearby device access.");}
                }
            };
            status(detect?"Listening for X-E5 · GPS paused":"Waiting for X-E5 · turn camera on");
            scanner.startScan(Collections.singletonList(new ScanFilter.Builder().setDeviceAddress(address).build()),
                new ScanSettings.Builder().setScanMode(detect?ScanSettings.SCAN_MODE_LOW_POWER:ScanSettings.SCAN_MODE_BALANCED).build(),scan);
        }catch(RuntimeException e){end("Check Bluetooth permissions and pairing.");}
    }
    private void waitFor(String op){
        note("Starting "+op);stage=op;h.removeCallbacks(timeout);h.postDelayed(timeout,12000);
    }
    private void read(UUID key,String op){
        waitFor(op);
        try{
            if(link.readCharacteristic(chars.get(key)))return;
        }catch(RuntimeException ignored){}
        retry("Could not read "+op);
    }
    private void write(UUID key,byte[] data,String op){
        waitFor(op);
        BluetoothGattCharacteristic c=chars.get(key);
        if(c==null){end("Missing X-E5 service for "+op);return;}
        ack=(c.getProperties()&BluetoothGattCharacteristic.PROPERTY_WRITE)!=0;
        int type=ack?BluetoothGattCharacteristic.WRITE_TYPE_DEFAULT:BluetoothGattCharacteristic.WRITE_TYPE_NO_RESPONSE;
        try{
            if(Build.VERSION.SDK_INT>=33){
                if(link.writeCharacteristic(c,data,type)==0)return;
            }else{
                c.setWriteType(type);c.setValue(data);
                if(link.writeCharacteristic(c))return;
            }
        }catch(RuntimeException ignored){}
        retry("Could not send "+op);
    }
    private void checkSetting(){
        BluetoothGattCharacteristic c=chars.get(ENABLED);
        if(c!=null&&(c.getProperties()&BluetoothGattCharacteristic.PROPERTY_READ)!=0)
            read(ENABLED,"location sync setting");
        else end("Cannot verify Smartphone Location Sync on this camera.");
    }
    private void enabled(){
        if(!ready){
            h.removeCallbacks(timeout);stage="idle";ready=true;
            disconnected=0;h.removeCallbacks(expiry);
            status("X-E5 connected · waiting for location");
            listen(interval);
        }else if(next!=null){
            if(elapsedRealtime()-fixAt>15000){next=null;stage="idle";h.removeCallbacks(timeout);return;}
            write(FIX,Geo.packet(next.getLatitude(),next.getLongitude(),next.getAltitude(),next.getSpeed(),next.getTime()),"location");
        }
    }
    private final BluetoothGattCallback events=new BluetoothGattCallback(){
        @Override public void onConnectionStateChange(BluetoothGatt g,int code,int state){
            if(g!=link)return;
            if(code!=0||state==BluetoothProfile.STATE_DISCONNECTED){
                if(ready)failures=0;
                retry("X-E5 disconnected ("+code+")");return;
            }
            if(state!=BluetoothProfile.STATE_CONNECTED)return;
            waitFor("MTU");
            try{if(g.requestMtu(247))return;}catch(RuntimeException ignored){}
            retry("Could not negotiate Bluetooth packet size");
        }
        @Override public void onMtuChanged(BluetoothGatt g,int size,int code){
            if(g!=link||!"MTU".equals(stage))return;
            if(code!=0||size<26){retry("Bluetooth packet size too small");return;}
            note("MTU "+size);waitFor("services");
            try{if(g.discoverServices())return;}catch(RuntimeException ignored){}
            retry("Could not discover services");
        }
        @Override public void onServicesDiscovered(BluetoothGatt g,int code){
            if(g!=link||!"services".equals(stage))return;
            if(code!=0){retry("Service discovery failed");return;}
            for(BluetoothGattService s:g.getServices())
                for(BluetoothGattCharacteristic c:s.getCharacteristics())chars.put(c.getUuid(),c);
            if(!chars.containsKey(FIX)||!chars.containsKey(CAMERA)){end("X-E5 location service unavailable.");return;}
            write(CLIENT,NAME,"device name");
        }
        @Override public void onCharacteristicRead(BluetoothGatt g,BluetoothGattCharacteristic c,int code){
            if(Build.VERSION.SDK_INT<33)onCharacteristicRead(g,c,c.getValue(),code);
        }
        @Override public void onCharacteristicRead(BluetoothGatt g,BluetoothGattCharacteristic c,byte[] data,int code){
            if(g!=link)return;
            if(code!=0||data==null){retry(stage+" failed ("+code+")");return;}
            if(CAMERA.equals(c.getUuid())){
                if(data.length!=4||(data[0]|data[1]|data[2]|data[3])==0){retry("Camera ID unavailable");return;}
                byte[] reply=data.clone();reply[3]|=0x20;
                write(CAMERA,reply,"camera registration");
            }else if(ENABLED.equals(c.getUuid())){
                if(data.length!=2||data[0]!=1||data[1]!=0){end("Turn on Smartphone Location Sync on the X-E5.");return;}
                enabled();
            }
        }
        @Override public void onCharacteristicWrite(BluetoothGatt g,BluetoothGattCharacteristic c,int code){
            if(g!=link)return;
            if(code!=0&&!(CLIENT.equals(c.getUuid())&&code==3)){retry(stage+" failed ("+code+")");return;}
            switch(stage){
                case "device name":read(CAMERA,"camera ID");break;
                case "camera registration":write(CLIENT,NAME,"registered name");break;
                case "registered name":
                    if(chars.containsKey(APP)&&(chars.get(APP).getProperties()&8)!=0)write(APP,new byte[]{(byte)128,1,1},"app info");
                    else checkSetting();
                    break;
                case "app info":checkSetting();break;
                case "location":
                    h.removeCallbacks(timeout);stage="idle";failures=0;
                    lastSent=fixAt;synced=System.currentTimeMillis();
                    accuracy=Math.round(next.getAccuracy());next=null;
                    status(ack?"X-E5 · location acknowledged":"X-E5 · location sent");
                    break;
            }
        }
    };
    private void listen(int seconds){
        if(!live||requested==seconds)return;
        try{
            if(!gps.isLocationEnabled()){end("Turn on phone location and start again.");return;}
            gps.removeUpdates(this);
            String provider=Build.VERSION.SDK_INT>=31&&gps.isProviderEnabled(LocationManager.FUSED_PROVIDER)
                ?LocationManager.FUSED_PROVIDER:LocationManager.GPS_PROVIDER;
            if(!gps.isProviderEnabled(provider)){end("Enable GPS and start again.");return;}
            note("Location interval "+seconds+" s");requested=seconds;
            if(Build.VERSION.SDK_INT>=31){
                LocationRequest req=new LocationRequest.Builder(seconds*1000L)
                    .setQuality(LocationRequest.QUALITY_HIGH_ACCURACY).setMinUpdateIntervalMillis(seconds*1000L).build();
                gps.requestLocationUpdates(provider,req,getMainExecutor(),this);
            }else gps.requestLocationUpdates(provider,seconds*1000L,0,this,Looper.getMainLooper());
        }catch(RuntimeException e){end("Allow precise location and start again.");}
    }
    @Override public void onLocationChanged(Location loc){
        if(!live||!ready)return;
        if(!Double.isFinite(loc.getLatitude())||!Double.isFinite(loc.getLongitude())||
                Math.abs(loc.getLatitude())>90||Math.abs(loc.getLongitude())>180)return;
        if(!loc.hasAccuracy()||loc.getAccuracy()>100){
            if(!message.startsWith("Waiting for better"))status("Waiting for better GPS accuracy");
            return;
        }
        long now=elapsedRealtime(),at=loc.getElapsedRealtimeNanos()/1000000;
        if(at<now-15000||at>now+1000||loc.getTime()<=0)return;
        if(previous!=null&&at<=previous.getElapsedRealtimeNanos()/1000000)return;
        double speed=loc.hasSpeed()?loc.getSpeed():-1;
        if(speed<0&&previous!=null)
            speed=Geo.estimatedSpeed(previous.distanceTo(loc),previous.getAccuracy()+loc.getAccuracy(),
                (loc.getElapsedRealtimeNanos()-previous.getElapsedRealtimeNanos())/1e9);
        previous=new Location(loc);
        int prior=interval;
        interval=Geo.interval(fixed,speed);
        if("idle".equals(stage)&&Geo.due(lastSent,at,Math.min(prior,interval))){
            next=new Location(loc);fixAt=at;checkSetting();
        }
        if(ready&&interval!=prior){listen(interval);Main.geoChanged();}
    }
    @Override public void onProviderDisabled(String p){if(ready)end("Location disabled. Turn it on and start again.");}
    @Override public void onProviderEnabled(String p){}
    @Override public void onStatusChanged(String p,int s,Bundle b){}
}
