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
    private static final String RED="804DAA8E-FFEB-4AB3-8E75-6EDD7303208D";
    private static final String BOOT="731893F9-744E-4899-B7E3-174106FF2B82";
    private static String startupUUID(ScanRecord record){
        if(record!=null&&record.getServiceUuids()!=null)
            for(android.os.ParcelUuid u:record.getServiceUuids()){
                String k=key(u.getUuid());
                if(RED.equals(k)||BOOT.equals(k))return k;
            }
        return "";
    }
    private void event(String kind,String text,int dbm){
        send(fields("Session",session,"Key",kind,"Text",text,"DBM",dbm));
    }
    private void finishObservation(String why){
        if(!measuring&&!watching)return;
        stopScan();
        if(measuring)event("intervalEnd",why,0);
        else event("standbyEnd",why,0);
        measuring=watching=false;
    }
    void disableDiagnostics(){if(releasing)close();else if(watching)finishObservation("Standby check stopped");}
    void observe(boolean measure){
        if(gatt!=null||pending!=null||(scan!=null&&!watching)){
            if(measure)event("intervalEnd","Finish the current Bluetooth task first.",0);
            return;
        }
        finishObservation("Standby check stopped");
        measuring=measure;watching=!measure;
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
                    if(scan!=this||result.getTimestampNanos()<observedAt)return;
                    try{
                        if(!address.equalsIgnoreCase(result.getDevice().getAddress()))return;
                        ScanRecord record=result.getScanRecord();
                        String service=startupUUID(record);
                        if(service.isEmpty())return;
                        byte[] data=record.getManufacturerSpecificData(1240);
                        send(fields("Key",measure?"intervalAd":"standbyAd","Text",service,
                            "Data",encode(data),"DBM",result.getRssi(),"Elapsed",result.getTimestampNanos()-observedAt));
                        if(!measure&&Wake.off(RED.equals(service),data))finishObservation("Standby observed");
                    }catch(SecurityException e){finishObservation("Allow nearby device access.");}
                }
            };
            ScanCallback active=scan;
            scanner.startScan(null,new ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build(),scan);
            ui.postDelayed(()->{if(scan==active)finishObservation(measure?"Measurement complete":"Standby unconfirmed");},measure?60000:20000);
        }catch(RuntimeException e){finishObservation("Bluetooth scan unavailable.");}
    }
    void cancelMeasurement(){if(measuring)finishObservation("Measurement canceled");}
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
        BluetoothGattCharacteristic power=chars.get(POWER);
        try{
            if(power!=null&&(power.getProperties()&2)!=0&&active.readCharacteristic(power)){
                ui.postDelayed(()->{if(active==gatt&&releasing)releaseAndListen();},1000);
                return;
            }
        }catch(RuntimeException ignored){}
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
        startup=recovering=gallery=ready=releasing=false;
        lastSignal=0;
        targetAddress="";
        stopScan();
        BluetoothGatt old=gatt;
        gatt=null;
        if(old!=null){
            try{old.disconnect();}catch(RuntimeException ignored){}
            try{old.close();}catch(RuntimeException ignored){}
        }
        chars.clear();
        subscriptions.clear();
        pending=null;
        device=null;
        discovering=false;
        connected=false;
        direct=false;
        mtu=23;
        session=0;
    }
    void find(JSONObject q){
        close();
        session=q.optLong("Session");
        BluetoothAdapter a=app.getSystemService(BluetoothManager.class).getAdapter();
        if(a==null||!a.isEnabled()){fail(q,"Turn on Bluetooth.");return;}
        String target=q.optString("Key");
        if("findQuick".equals(q.optString("Op"))){
            String last=target.isEmpty()?app.prefs.getString("paired",""):target;
            for(BluetoothDevice d:a.getBondedDevices())if(last.equalsIgnoreCase(d.getAddress())){
                device=d;direct=true;targetAddress=last;
                gallery="gallery".equals(q.optString("Text"));
                if(gallery)checkStartup(a,q,last);else reply(q);
                return;
            }
        }
        search(a,q,target,false);
    }
    private void checkStartup(BluetoothAdapter a,JSONObject q,String address){
        scanner=a.getBluetoothLeScanner();
        if(scanner==null){reply(q);return;}
        scan=new ScanCallback(){
            @Override public void onScanFailed(int code){
                if(scan==this){stopScan();reply(q);}
            }
            @Override public void onScanResult(int type,ScanResult r){
                if(scan!=this)return;
                try{
                    if(!address.equalsIgnoreCase(r.getDevice().getAddress()))return;
                    ScanRecord record=r.getScanRecord();
                    String service=startupUUID(record);
                    if(!service.isEmpty()){
                        if(!Wake.off(RED.equals(service),record.getManufacturerSpecificData(1240)))return;
                        startup=true;
                    }else if(record==null||record.getServiceUuids()==null&&record.getDeviceName()==null)return;
                    stopScan();
                    reply(q,"Text",startup?"startup":"normal","DBM",r.getRssi());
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
                    if(!startupUUID(result.getScanRecord()).isEmpty())return;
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
    void operation(JSONObject q){
        if(q.optLong("Session")!=session||device==null){fail(q,"Bluetooth disconnected.");return;}
        if(pending!=null){fail(q,"Previous Bluetooth operation still pending.");return;}
        pending=q;
        try{
            if(waiting("connect")){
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
                if(waiting("read"))started=gatt.readCharacteristic(c);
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
        if(status!=BluetoothGatt.GATT_SUCCESS){fail(q,"GATT "+status+" on "+key(c.getUuid()).substring(0,4));return;}
        if("subscribe".equals(op))subscriptions.add(c);
        if("unsubscribe".equals(op))subscriptions.remove(c);
        if("write".equals(op)&&key(c.getUuid()).startsWith("F557D96B"))
            app.prefs.edit().putString("paired",device.getAddress()).apply();
        reply(q,"Data",encode(data));
    }
    private final BluetoothGattCallback callback=new BluetoothGattCallback(){
        @Override public void onConnectionStateChange(BluetoothGatt g,int status,int state){
            if(g!=gatt)return;
            if(status!=0||state==BluetoothProfile.STATE_DISCONNECTED){end("Bluetooth disconnected ("+status+").");return;}
            if(state!=BluetoothProfile.STATE_CONNECTED)return;
            connected=true;
            try{
                if(!g.requestMtu(247))discover(g);
                else ui.postDelayed(()->discover(g),3000);
            }catch(RuntimeException e){end("Unable to negotiate Bluetooth transfer size.");}
        }
        @Override public void onReadRemoteRssi(BluetoothGatt g,int rssi,int status){
            if(g==gatt&&ready&&status==0)event("signal","",rssi);
        }
        @Override public void onMtuChanged(BluetoothGatt g,int size,int status){
            if(g!=gatt)return;
            if(status==0)mtu=size;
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
            complete(g,c,"read",status,c.getValue());
        }
        @Override public void onCharacteristicRead(BluetoothGatt g,BluetoothGattCharacteristic c,byte[] data,int status){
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
