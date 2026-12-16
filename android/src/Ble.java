package app.frameport;

import android.bluetooth.*;
import android.bluetooth.le.*;
import android.util.Base64;
import java.util.*;
import org.json.JSONObject;
import static app.frameport.Main.*;

// Only the main looper owns the link. A callback for a previous connection
// cannot acknowledge a command or a settings block on a new connection.
final class Ble {
    private static final UUID CCC=UUID.fromString("00002902-0000-1000-8000-00805f9b34fb");
    private final Main app;
    private final Map<String,BluetoothGattCharacteristic> chars=new HashMap<>();
    private BluetoothLeScanner scanner;
    private ScanCallback scan;
    private BluetoothDevice device;
    private BluetoothGatt gatt;
    private JSONObject pending;
    private boolean discovering, direct, connected;
    private boolean startup, recovering, gallery, watching, measuring, ready, releasing;
    private long lastSignal, observedAt;
    private String targetAddress="";
    private static final String POWER="F90F7D3A-3B64-45C6-AB21-933900184837";
    private boolean diagnostics, registeringWake;
    private Wake.Counts counts;
    private long powerStart;
    static Wake.Record inspect(ScanRecord record){
        Wake.Record r=new Wake.Record();
        if(record==null)return r;
        if(record.getServiceUuids()!=null)
            for(android.os.ParcelUuid u:record.getServiceUuids())r.service(key(u.getUuid()),"UUID list");
        r.data=record.getManufacturerSpecificData(1240);
        r.parse(record.getBytes());
        return r;
    }
    private void debug(String line){if(diagnostics)event("wakeDetail",line,0);}
    private void powerResult(BluetoothGattCharacteristic c,int status,byte[] data,String callback){
        if(!diagnostics&&!releasing)return;
        String bytes=status==0&&data!=null&&data.length==2?
            String.format(Locale.ROOT,"%02X %02X",data[0],data[1]):"omitted";
        event("wakeDetail","F90F · "+callback+" · service "+Wake.label(key(c.getService().getUuid()))+
            " · GATT "+status+" · "+(android.os.SystemClock.elapsedRealtime()-powerStart)+" ms · "+
            (data==null?0:data.length)+" B · wire "+bytes,0);
    }
    private void event(String kind,String text,int dbm){
        send(fields("Session",session,"Key",kind,"Text",text,"DBM",dbm));
    }
    private void finishObservation(String why){
        if(!measuring&&!watching)return;
        stopScan();
        if(counts!=null)why+=(why.isEmpty()?"":"\n")+counts.summary();
        event(measuring?"intervalEnd":"standbyEnd",why,0);
        counts=null;
        measuring=watching=false;
    }
    void disableDiagnostics(){diagnostics=false;if(releasing)close();else if(watching)finishObservation("Sleep or standby check stopped");}
    void observe(boolean measure){
        if(gatt!=null||pending!=null||(scan!=null&&!watching)){
            if(measure)event("intervalEnd","Finish the current Bluetooth task first.",0);
            return;
        }
        finishObservation("Sleep or standby check stopped");
        measuring=measure;watching=!measure;counts=new Wake.Counts();
        try{
            BluetoothAdapter a=app.getSystemService(BluetoothManager.class).getAdapter();
            String address=app.prefs.getString("paired","");
            if(a==null||!a.isEnabled()){finishObservation("Turn on Bluetooth.");return;}
            if(address.isEmpty()||a.getRemoteDevice(address).getBondState()!=BluetoothDevice.BOND_BONDED){
                finishObservation("Pair the X-E5 with the switch on first.");return;
            }
            scanner=a.getBluetoothLeScanner();
            if(scanner==null){finishObservation("Bluetooth scanning unavailable.");return;}
            observedAt=android.os.SystemClock.elapsedRealtimeNanos();
            if(measure)event("intervalBegin","",0);
            scan=new ScanCallback(){
                @Override public void onScanFailed(int code){
                    if(scan==this)finishObservation("Bluetooth scan failed ("+code+").");
                }
                @Override public void onScanResult(int type,ScanResult result){
                    if(scan!=this)return;
                    counts.callbacks++;
                    long elapsed=result.getTimestampNanos()-observedAt;
                    if(elapsed<0){counts.stale++;return;}
                    try{
                        if(!address.equalsIgnoreCase(result.getDevice().getAddress())){
                            ScanRecord other=result.getScanRecord();
                            if(other!=null&&other.getServiceUuids()!=null)
                                for(android.os.ParcelUuid u:other.getServiceUuids()){
                                    String id=key(u.getUuid());
                                    if(Wake.RED.equals(id)||Wake.BOOT.equals(id)){counts.otherStartup++;break;}
                                }
                            return;
                        }
                        Wake.Record r=inspect(result.getScanRecord());
                        counts.matched(r);
                        if(counts.paired<=40)
                            event(measure?"intervalDetail":"standbyDetail",
                                String.format(Locale.ROOT,"+%.3fs · %d dBm · %s",elapsed/1e9,result.getRssi(),r.summary()),0);
                        if(r.service.isEmpty())return;
                        // Only the marker and switch bit are needed by the shared decoder.
                        byte[] safe=null;
                        if(r.valid()){
                            int flag=Wake.RED.equals(r.service)?6:5;
                            safe=new byte[flag+1];safe[0]=r.data[0];safe[flag]=(byte)(r.data[flag]&1);
                        }
                        send(fields("Key",measure?"intervalAd":"standbyAd","Text",r.service,
                            "Data",encode(safe),"DBM",result.getRssi(),"Elapsed",elapsed));
                        // The shared decoder logs the result. Keep interval scans running.
                        if(!measure&&r.valid())finishObservation("");
                    }catch(SecurityException e){finishObservation("Allow nearby device access.");}
                }
            };
            ScanCallback active=scan;
            scanner.startScan(null,new ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build(),scan);
            ui.postDelayed(()->{if(scan==active)finishObservation(measure?"Measurement complete":"Sleep or standby unconfirmed");},60000);
        }catch(RuntimeException e){finishObservation("Bluetooth scan unavailable.");}
    }
    void cancelMeasurement(){if(measuring)finishObservation("Measurement canceled");}
    boolean busyForLocation(){return session!=0||gatt!=null||pending!=null||measuring||releasing;}
    void ready(){ready=true;signal();}
    void signal(){
        long now=android.os.SystemClock.elapsedRealtime();
        if(!ready||pending!=null||releasing||gatt==null||now-lastSignal<3000)return;
        lastSignal=now;
        try{gatt.readRemoteRssi();}catch(RuntimeException ignored){}
    }
    void releaseGallery(){
        if(!ready||pending!=null||gatt==null){close();return;}
        BluetoothGatt active=gatt;
        releasing=true;
        powerStart=android.os.SystemClock.elapsedRealtime();
        BluetoothGattCharacteristic power=chars.get(POWER);
        try{
            if(power!=null&&(power.getProperties()&2)!=0&&active.readCharacteristic(power)){
                ui.postDelayed(()->{if(active==gatt&&releasing){event("wakeDetail","Final F90F read timed out",0);releaseAndListen();}},1000);
                return;
            }
        }catch(RuntimeException ignored){}
        event("wakeDetail","Final F90F read unavailable",0);
        releaseAndListen();
    }
    private void releaseAndListen(){close();observe(false);}
    private int mtu=23;
    long session;

    Ble(Main a){app=a;}
    private static String key(UUID uuid){
        String s=uuid.toString().toUpperCase(Locale.ROOT);
        if(s.startsWith("0000")&&s.endsWith("-0000-1000-8000-00805F9B34FB"))return s.substring(4,8);
        return s;
    }
    private static String encode(byte[] data){
        return data==null?"":Base64.encodeToString(data,Base64.NO_WRAP);
    }
    private void stopScan(){
        try{if(scan!=null)scanner.stopScan(scan);}catch(RuntimeException ignored){}
        scan=null;
    }
    void close(){
        finishObservation("Measurement canceled");
        startup=recovering=gallery=ready=releasing=registeringWake=false;
        lastSignal=0;
        targetAddress="";
        stopScan();
        dropGatt();
        device=null;
        direct=false;
        session=0;
        app.resumeAfterGallery();
    }
    // Retire the old GATT before disconnecting, so even delayed callbacks
    // cannot complete a request on the next link.
    private void dropGatt(){
        BluetoothGatt old=gatt;
        gatt=null;
        if(old!=null){
            try{old.disconnect();}catch(RuntimeException ignored){}
            try{old.close();}catch(RuntimeException ignored){}
        }
        chars.clear();
        subscriptions.clear();
        pending=null;
        discovering=false;
        connected=false;
        mtu=23;
    }
    void find(JSONObject q){
        close();
        session=q.optLong("Session");
        long delay="tools".equals(q.optString("Text"))?LocationShare.toolDelay():0;
        if(delay>0){
            ui.postDelayed(()->{
                if(session!=q.optLong("Session"))return;
                if(LocationShare.active){fail(q,"Stop location sharing before using camera tools.");return;}
                try{find(q);}catch(RuntimeException e){fail(q,"Could not start Bluetooth. Check nearby device access.");}
            },delay);
            return;
        }
        BluetoothAdapter a=app.getSystemService(BluetoothManager.class).getAdapter();
        if(a==null||!a.isEnabled()){fail(q,"Turn on Bluetooth.");return;}
        diagnostics=q.optBoolean("Diagnostics");
        String target=q.optString("Key");
        if("findQuick".equals(q.optString("Op"))){
            String last=target.isEmpty()?app.prefs.getString("paired",""):target;
            for(BluetoothDevice d:a.getBondedDevices())if(last.equalsIgnoreCase(d.getAddress())){
                device=d;direct=true;targetAddress=last;
                gallery="gallery".equals(q.optString("Text"));
                if(gallery||"tools".equals(q.optString("Text")))checkStartup(a,q,last);else reply(q);
                return;
            }
        }
        if(!target.isEmpty()&&"tools".equals(q.optString("Text"))){
            fail(q,"The X-E5 is no longer paired. Check Bluetooth settings.");return;
        }
        search(a,q,target,false);
    }
    private void checkStartup(BluetoothAdapter a,JSONObject q,String address){
        scanner=a.getBluetoothLeScanner();
        if(scanner==null){debug("Scanner unavailable · direct fallback");reply(q);return;}
        scan=new ScanCallback(){
            @Override public void onScanFailed(int code){
                if(scan==this){debug("Discovery scan failed · "+code);stopScan();reply(q);}
            }
            @Override public void onScanResult(int type,ScanResult r){
                if(scan!=this)return;
                try{
                    if(!address.equalsIgnoreCase(r.getDevice().getAddress()))return;
                    ScanRecord record=r.getScanRecord();
                    Wake.Record ad=inspect(record);
                    if(diagnostics)debug("Discovery · "+ad.summary());
                    if(!ad.service.isEmpty()){
                        if(ad.galleryPath().isEmpty())return;
                        startup=registeringWake=true;
                    }else if(record==null||record.getServiceUuids()==null&&record.getDeviceName()==null)return;
                    stopScan();
                    reply(q,"Text",startup?ad.galleryPath():"normal","DBM",r.getRssi());
                }catch(SecurityException e){stopScan();fail(q,"Allow nearby device access.");}
            }
        };
        ScanCallback active=scan;
        try{scanner.startScan(null,new ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build(),scan);}
        catch(RuntimeException e){stopScan();reply(q);return;}
        ui.postDelayed(()->{if(scan==active){stopScan();reply(q,"Text","direct");}},2000);
    }
    // A bonded address is a hint. Fall back to a fresh scan if the direct
    // link stalls. On stats recovery the address must still match.
    private void search(BluetoothAdapter a,JSONObject q,String target,boolean retry){
        scanner=a.getBluetoothLeScanner();
        if(scanner==null){fail(q,"Bluetooth scanning unavailable.");return;}
        scan=new ScanCallback(){
            @Override public void onScanFailed(int code){
                if(scan!=this)return;
                stopScan();
                fail(q,"Bluetooth scan failed ("+code+").");
            }
            @Override public void onScanResult(int type,ScanResult result){
                if(scan!=this)return;
                BluetoothDevice d=result.getDevice();
                try{
                    if(!inspect(result.getScanRecord()).service.isEmpty())return;
                    String n=result.getScanRecord()==null?null:result.getScanRecord().getDeviceName();
                    if(n==null)n=d.getName();
                    if(!target.isEmpty()){
                        if(!target.equalsIgnoreCase(d.getAddress()))return;
                    }else if(n==null||!n.toUpperCase(Locale.ROOT).replace("-","").replace(" ","").contains("XE5"))return;
                    stopScan();
                    device=d;if(retry)operation(q);else reply(q);
                }catch(SecurityException denied){stopScan();fail(q,"Allow access to nearby devices.");}
            }
        };
        ScanCallback active=scan;
        scanner.startScan(null,new ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build(),scan);
        ui.postDelayed(()->{
            if(scan==active){stopScan();fail(q,"No X-E5 found. Choose Pairing on your camera and check Bluetooth permissions.");}
        },30000);
    }
    private boolean waiting(String op){
        return pending!=null&&op.equals(pending.optString("Op"));
    }
    private void fallback(){
        JSONObject q=pending;
        String target=targetAddress;
        boolean wasStartup=startup, wasGallery=gallery;
        close();
        targetAddress=target;startup=wasStartup;gallery=wasGallery;recovering=true;
        session=q.optLong("Session");
        try{search(app.getSystemService(BluetoothManager.class).getAdapter(),q,target,true);}
        catch(RuntimeException e){fail(q,"Bluetooth scan unavailable.");}
    }
    private void end(String error){
        if(releasing){releaseAndListen();return;}
        if(registeringWake){
            JSONObject failed=pending;
            debug("Wake link ended · "+error);
            dropGatt();
            if(failed!=null)fail(failed,error);
            return;
        }
        if(direct&&(!connected||gallery)&&waiting("connect")){
            if(gallery)event("handoff",error,0);
            fallback();return;
        }
        JSONObject q=pending;
        long id=session;
        close();
        if(q!=null)fail(q,error);
        send(fields("Session",id,"Key","lost"));
    }
    private void discover(BluetoothGatt g){
        if(gatt!=g||discovering||!waiting("connect"))return;
        discovering=true;
        try{if(!g.discoverServices())end("Couldn’t discover X-E5 services.");}
        catch(RuntimeException e){end("Bluetooth unavailable.");}
    }
    // Remote boot uses its own GATT. Do not negotiate MTU, discover services
    // or register on this link. Wait for the camera to release it first.
    private long wakeRequestedAt;
    private void boot(JSONObject q){
        wakeRequestedAt=android.os.SystemClock.elapsedRealtime();
        pending=q;
        debug("Wake link requested · waiting for camera disconnect");
        try{
            gatt=device.connectGatt(app,false,callback,BluetoothDevice.TRANSPORT_LE,BluetoothDevice.PHY_LE_1M_MASK,ui);
            if(gatt==null){finishBoot(q,"link unavailable");return;}
            BluetoothGatt link=gatt;
            ui.postDelayed(()->{
                if(pending==q&&gatt==link)scanAfterBoot(q,"wake link timeout");
            },Wake.LINK_MS);
        }catch(RuntimeException e){finishBoot(q,"wake link unavailable");}
    }
    private void finishBoot(JSONObject q,String result){
        if(pending!=q)return;
        stopScan();
        dropGatt();
        // Include the link and scan in the minimum. Stop or a new session
        // clears pending, invalidating the delayed callback.
        pending=q;
        long elapsed=android.os.SystemClock.elapsedRealtime()-wakeRequestedAt;
        long wait=Wake.remainingMs(elapsed);
        debug("Wake scan · "+result+" · elapsed "+elapsed+" ms · remaining "+wait+" ms");
        if(wait>0)ui.postDelayed(()->completeBoot(q,result),wait);
        else completeBoot(q,result);
    }
    private void completeBoot(JSONObject q,String result){
        if(pending!=q)return;
        pending=null;
        debug("Wake to gallery connection · "+(android.os.SystemClock.elapsedRealtime()-wakeRequestedAt)+" ms");
        reply(q,"Text",result);
    }
    private void scanAfterBoot(JSONObject q,String reason){
        debug("Wake link ended · "+reason+" · scanning for paired camera");
        dropGatt();
        pending=q;
        final long since=android.os.SystemClock.elapsedRealtimeNanos();
        scan=new ScanCallback(){
            @Override public void onScanFailed(int code){
                if(scan==this)finishBoot(q,"scan failed ("+code+")");
            }
            @Override public void onScanResult(int type,ScanResult r){
                if(scan!=this||pending!=q)return;
                try{
                    String address=r.getDevice().getAddress();
                    if(!targetAddress.equalsIgnoreCase(address))return;
                    Wake.Record ad=inspect(r.getScanRecord());
                    if(ad.normalAfter(targetAddress,address,since,r.getTimestampNanos()))
                        finishBoot(q,"normal advertisement");
                }catch(SecurityException e){finishBoot(q,"scan permission unavailable");}
            }
        };
        ScanCallback active=scan;
        try{
            scanner.startScan(null,new ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build(),active);
            ui.postDelayed(()->{
                if(scan==active)finishBoot(q,"no normal advertisement within 8 s");
            },Wake.SCAN_MS);
        }catch(RuntimeException e){finishBoot(q,"scan unavailable");}
    }
    void operation(JSONObject q){
        if(q.optLong("Session")!=session||device==null){fail(q,"Bluetooth disconnected.");return;}
        String op=q.optString("Op");
        if("wakeBoot".equals(op)||"wakeReset".equals(op)||"wakeRegistered".equals(op)){
            if(!registeringWake||!startup||!targetAddress.equalsIgnoreCase(device.getAddress())
                    ||device.getBondState()!=BluetoothDevice.BOND_BONDED){
                fail(q,"Wake target is no longer paired.");return;
            }
            if("wakeBoot".equals(op)){
                if(pending!=null||gatt!=null||scan!=null){fail(q,"Bluetooth already active.");return;}
                boot(q);return;
            }
            if("wakeReset".equals(op)){
                stopScan();
                dropGatt();
                debug("Retired wake link · same bonded camera retained");
            }else{
                if(!connected||gatt==null||pending!=null){fail(q,"Wake link lost during registration.");return;}
                registeringWake=false;
            }
            reply(q);return;
        }
        if(pending!=null){fail(q,"Previous Bluetooth operation still pending.");return;}
        pending=q;
        try{
            if(waiting("connect")){
                if(registeringWake&&(!targetAddress.equalsIgnoreCase(device.getAddress())||
                        device.getBondState()!=BluetoothDevice.BOND_BONDED)){
                    pending=null;fail(q,"Wake target is no longer paired.");return;
                }
                gatt=device.connectGatt(app,false,callback,BluetoothDevice.TRANSPORT_LE,BluetoothDevice.PHY_LE_1M_MASK,ui);
                if(gatt==null)end("Bluetooth connection failed.");
                else{
                    BluetoothGatt attempt=gatt;
                    // Only a previously bonded X-E5 can start in parallel.
                    // First-time pairing must keep the Android prompt visible.
                    if(direct&&"fast".equals(q.optString("Key")))app.fastConnect(session);
                    if(direct)ui.postDelayed(()->{
                        if(attempt==gatt&&!connected&&pending==q)end("Initial link timed out.");
                    },startup?12000:6000);
                    ui.postDelayed(()->{if(attempt==gatt&&pending==q)end("X-E5 connection timed out.");},25000);
                }
                return;
            }
            BluetoothGattCharacteristic c=chars.get(q.optString("Key"));
            boolean started=false;
            if(gatt!=null&&c!=null){
                if(waiting("read")){
                    if(POWER.equals(key(c.getUuid())))powerStart=android.os.SystemClock.elapsedRealtime();
                    started=gatt.readCharacteristic(c);
                }
                else if(waiting("write")){
                    c.setWriteType((c.getProperties()&BluetoothGattCharacteristic.PROPERTY_WRITE)!=0?
                        BluetoothGattCharacteristic.WRITE_TYPE_DEFAULT:BluetoothGattCharacteristic.WRITE_TYPE_NO_RESPONSE);
                    byte[] data=Base64.decode(q.optString("Data"),Base64.DEFAULT);
                    if(data.length>mtu-3){
                        pending=null;
                        fail(q,"Bluetooth packet too small for this transfer. Reconnect the camera.");
                        return;
                    }
                    c.setValue(data);
                    started=gatt.writeCharacteristic(c);
                }else{
                    boolean on=waiting("subscribe");
                    BluetoothGattDescriptor desc=c.getDescriptor(CCC);
                    if(on==cIsSubscribed(c)){pending=null;reply(q);return;}
                    if(desc!=null&&gatt.setCharacteristicNotification(c,on)){
                        desc.setValue(!on?BluetoothGattDescriptor.DISABLE_NOTIFICATION_VALUE:
                            (c.getProperties()&BluetoothGattCharacteristic.PROPERTY_NOTIFY)!=0?
                            BluetoothGattDescriptor.ENABLE_NOTIFICATION_VALUE:BluetoothGattDescriptor.ENABLE_INDICATION_VALUE);
                        started=gatt.writeDescriptor(desc);
                    }
                }
            }
            if(started)return;
        }catch(RuntimeException ignored){}
        pending=null;
        fail(q,"Bluetooth could not start "+q.optString("Op")+".");
    }
    private final Set<BluetoothGattCharacteristic> subscriptions=new HashSet<>();
    private boolean cIsSubscribed(BluetoothGattCharacteristic c){return subscriptions.contains(c);}
    private void complete(BluetoothGatt g,BluetoothGattCharacteristic c,String op,int status,byte[] data){
        if(g==gatt&&releasing&&"read".equals(op)&&POWER.equals(key(c.getUuid()))){
            if(status==0)send(fields("Key","finalPower","Data",encode(data)));
            releaseAndListen();return;
        }
        if(g!=gatt||!waiting(op)||chars.get(pending.optString("Key"))!=c)return;
        JSONObject q=pending;
        pending=null;
        if(status!=BluetoothGatt.GATT_SUCCESS){
            // Retire a failed registration before a late disconnect can mask its status.
            if(status==133&&"toolRegistration".equals(q.optString("Text")))dropGatt();
            fail(q,"GATT "+status+" on "+key(c.getUuid()).substring(0,4));return;
        }
        if("subscribe".equals(op))subscriptions.add(c);
        if("unsubscribe".equals(op))subscriptions.remove(c);
        if("write".equals(op)&&key(c.getUuid()).startsWith("F557D96B"))
            app.prefs.edit().putString("paired",device.getAddress()).apply();
        reply(q,"Data",encode(data));
    }
    private final BluetoothGattCallback callback=new BluetoothGattCallback(){
        @Override public void onConnectionStateChange(BluetoothGatt g,int status,int state){
            if(g!=gatt)return;
            if(waiting("wakeBoot")){
                if(state==BluetoothProfile.STATE_DISCONNECTED||status!=0)
                    scanAfterBoot(pending,"state "+state+" · GATT "+status);
                else if(state==BluetoothProfile.STATE_CONNECTED)
                    debug("Wake link connected · waiting for camera handoff");
                return;
            }
            if(status!=0||state==BluetoothProfile.STATE_DISCONNECTED){end("Bluetooth disconnected ("+status+").");return;}
            if(state!=BluetoothProfile.STATE_CONNECTED)return;
            connected=true;
            try{
                boolean requested=g.requestMtu(247);
                if(registeringWake)debug("Wake MTU request 247 · accepted "+requested);
                if(!requested)discover(g);
                else ui.postDelayed(()->{
                    if(g!=gatt||discovering||!waiting("connect"))return;
                    if(registeringWake)debug("No MTU callback within 3 s · discovering services with current MTU");
                    discover(g);
                },3000);
            }catch(RuntimeException e){end("Unable to negotiate Bluetooth transfer size.");}
        }
        @Override public void onReadRemoteRssi(BluetoothGatt g,int rssi,int status){
            if(g==gatt&&ready&&status==0)event("signal","",rssi);
        }
        @Override public void onMtuChanged(BluetoothGatt g,int size,int status){
            if(g!=gatt)return;
            if(status==0)mtu=size;
            if(registeringWake)debug("Wake MTU callback · GATT "+status+" · size "+size+" · effective "+mtu);
            discover(g);
        }
        @Override public void onServicesDiscovered(BluetoothGatt g,int status){
            if(g!=gatt||!waiting("connect"))return;
            if(status!=0){end("Service discovery failed ("+status+").");return;}
            String service="";
            Map<String,Integer> props=new HashMap<>();
            for(BluetoothGattService s:g.getServices()){
                for(BluetoothGattCharacteristic c:s.getCharacteristics()){
                    String k=key(c.getUuid());
                    if(k.startsWith("98934B2C"))service=key(s.getUuid());
                    if(gallery&&POWER.equals(k)){
                        String parent=key(s.getUuid());
                        if(diagnostics)debug("F90F candidate · service "+Wake.label(parent)+" · properties 0x"+Integer.toHexString(c.getProperties()));
                        BluetoothGattCharacteristic prev=chars.get(k);
                        if(prev!=null&&Wake.rank(parent,c.getProperties())<
                            Wake.rank(key(prev.getService().getUuid()),prev.getProperties()))continue;
                    }
                    chars.put(k,c);
                    props.put(k,c.getProperties());
                }
            }
            if(gallery&&!chars.containsKey("F557D96B-8284-4667-8793-B971C1DECA2A")){end("Waiting for X-E5 gallery services.");return;}
            JSONObject q=pending;
            pending=null;
            reply(q,"Path",startup?"startup":recovering?"recovered":direct?"direct":"","Text",device.getAddress(),"Props",new JSONObject(props),"Key",service,"MTU",mtu);
        }
        @Override public void onCharacteristicRead(BluetoothGatt g,BluetoothGattCharacteristic c,int status){
            readResult(g,c,status,c.getValue(),"legacy callback");
        }
        @Override public void onCharacteristicRead(BluetoothGatt g,BluetoothGattCharacteristic c,byte[] data,int status){
            readResult(g,c,status,data,"value callback");
        }
        private void readResult(BluetoothGatt g,BluetoothGattCharacteristic c,int status,byte[] data,String callback){
            if(g==gatt&&c==chars.get(POWER)&&(releasing||waiting("read")))powerResult(c,status,data,callback);
            complete(g,c,"read",status,data);
        }
        @Override public void onCharacteristicWrite(BluetoothGatt g,BluetoothGattCharacteristic c,int status){
            complete(g,c,"write",status,null);
        }
        @Override public void onDescriptorWrite(BluetoothGatt g,BluetoothGattDescriptor d,int status){
            if(!CCC.equals(d.getUuid()))return;
            complete(g,d.getCharacteristic(),waiting("subscribe")?"subscribe":"unsubscribe",status,null);
        }
        @Override public void onCharacteristicChanged(BluetoothGatt g,BluetoothGattCharacteristic c){
            onCharacteristicChanged(g,c,c.getValue());
        }
        @Override public void onCharacteristicChanged(BluetoothGatt g,BluetoothGattCharacteristic c,byte[] data){
            if(g==gatt)send(fields("Session",session,"Key",key(c.getUuid()),"Data",encode(data)));
        }
    };
}
