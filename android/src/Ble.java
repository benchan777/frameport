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
    private JSONObject origin;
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
                device=d;direct=true;origin=q;reply(q);return;
            }
        }
        search(a,q,target,false);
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
        String target=origin.optString("Key");
        close();
        session=q.optLong("Session");
        try{search(app.getSystemService(BluetoothManager.class).getAdapter(),q,target,true);}
        catch(RuntimeException e){fail(q,"Bluetooth scan unavailable.");}
    }
    private void end(String error){
        if(direct&&!connected&&waiting("connect")){fallback();return;}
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
                    if(direct)ui.postDelayed(()->{if(attempt==gatt&&!connected&&pending==q)fallback();},6000);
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
            JSONObject q=pending;
            pending=null;
            reply(q,"Text",device.getAddress(),"Props",new JSONObject(props),"Key",service,"MTU",mtu);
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
