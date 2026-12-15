package app.frameport;

import android.app.Activity;
import android.content.*;
import android.graphics.Color;
import android.os.*;
import android.view.*;
import android.webkit.*;
import org.json.*;
import java.util.concurrent.*;
import java.nio.charset.StandardCharsets;
import static android.Manifest.permission.*;

public final class Main extends Activity {
    static { System.loadLibrary("frameport"); }
    private static native byte[] call(int op, byte[] in);
    static final Handler ui = new Handler(Looper.getMainLooper());
    static final ExecutorService workers = Executors.newFixedThreadPool(6);
    static final ExecutorService disk = Executors.newSingleThreadExecutor();
    private static Main current;
    private static boolean running;
    private WebView web;
    private android.widget.FrameLayout frame;
    boolean dark;
    private Ble ble;
    private Wifi wifi;
    private Storage files;
    private JSONObject permission;
    SharedPreferences prefs;

    static String rpc(int op, String input) {
        return new String(call(op,input.getBytes(StandardCharsets.UTF_8)),StandardCharsets.UTF_8);
    }
    static JSONObject fields(Object... pairs) {
        JSONObject v = new JSONObject();
        try {
            for(int i=0;i<pairs.length;i+=2) v.put((String)pairs[i],pairs[i+1]);
        } catch(JSONException e) { throw new IllegalArgumentException(e); }
        return v;
    }
    static void send(JSONObject message) { call(3,message.toString().getBytes(StandardCharsets.UTF_8)); }
    static void reply(JSONObject q, Object... pairs) {
        if(q==null || q.optLong("ID")==0) return;
        JSONObject r=fields(pairs);
        try { r.put("ID",q.optLong("ID")); } catch(JSONException ignored) { return; }
        send(r);
    }
    static void fail(JSONObject q,String msg) { reply(q,"Error",msg); }

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        current=this;
        if(Build.VERSION.SDK_INT>=33)getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
            android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT,this::onBackPressed);
        prefs=getSharedPreferences("Frameport",MODE_PRIVATE);
        ble=new Ble(this);
        wifi=new Wifi(this);
        files=new Storage(this);
        web=new WebView(this);
        web.setBackgroundColor(Color.rgb(246,246,247));
        web.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
        WebSettings s=web.getSettings();
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setBlockNetworkLoads(true);
        s.setJavaScriptEnabled(true);
        web.setWebViewClient(new WebViewClient(){
            @Override public boolean shouldOverrideUrlLoading(WebView v,WebResourceRequest request){return true;}
        });
        web.addJavascriptInterface(new Bridge(),"Native");
        frame=new android.widget.FrameLayout(this);
        frame.addView(web);
        if(Build.VERSION.SDK_INT>=35){
            frame.setOnApplyWindowInsetsListener((v,insets)->{
                android.graphics.Insets p=insets.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout()|WindowInsets.Type.ime());
                v.setPadding(p.left,p.top,p.right,p.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        setContentView(frame);
        String html=rpc(0,getFilesDir().getAbsolutePath());
        theme(html.contains("data-theme=\"dark\""));
        web.loadDataWithBaseURL("https://frameport.invalid/",html,"text/html","UTF-8",null);
        if(!running){
            running=true;
            new Thread(()->{
                for(;;){
                    try{
                        JSONObject q=new JSONObject(rpc(2,""));
                        ui.post(()->{
                            if(current!=null)current.handle(q);
                            else fail(q,"Frameport was closed.");
                        });
                    }catch(JSONException bad){throw new IllegalStateException(bad);}
                }
            },"Camera commands").start();
        }
    }
    private void theme(boolean darkMode){
        dark=darkMode;
        int color=dark?0xff19191b:0xfff6f6f7;
        frame.setBackgroundColor(color);
        web.setBackgroundColor(color);
        getWindow().setStatusBarColor(color);
        getWindow().setNavigationBarColor(color);
        getWindow().getDecorView().setSystemUiVisibility(dark?0:View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR|View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR);
    }
    void fastConnect(long session){
        if(current==this&&ble.session==session)wifi.prepare(session);
    }
    @Override protected void onPause(){wifi.onPause();super.onPause();}
    @Override protected void onResume(){super.onResume();wifi.onResume();
        if(geoReady)beginGeo(false);else renderGeo();}
    private boolean geoPermission,visible,geoReady;
    @Override protected void onStart(){super.onStart();visible=true;}
    @Override protected void onStop(){
        visible=false;
        super.onStop();
    }
    static void geoChanged(){
        if(current!=null)current.renderGeo();
    }
    private void renderGeo(){
        if(current!=this||web==null)return;
        JSONObject state=fields("active",LocationShare.active,"pending",geoPermission||geoReady,
            "report",LocationShare.report(),"message",LocationShare.message,"interval",LocationShare.interval,
            "last",LocationShare.synced,"accuracy",LocationShare.accuracy,
            "fixed",prefs.getInt("geoInterval",0));
        web.evaluateJavascript("window.showGeo&&window.showGeo("+state+")",null);
    }
    private void geoError(String error){
        geoReady=false;geoPermission=false;
        LocationShare.message=error;renderGeo();
    }
    private void beginGeo(boolean ask){
        if(current!=this||LocationShare.active||geoPermission)return;
        if(!visible){geoError("Start sharing with Frameport open.");return;}
        if(ble.busyForLocation()||permission!=null){geoError("Finish the current camera task first.");return;}
        if(prefs.getString("paired","").isEmpty()){geoError("Connect to the X-E5 once, then disconnect before sharing.");return;}
        int api=Build.VERSION.SDK_INT;
        java.util.ArrayList<String> needed=new java.util.ArrayList<>();
        if(api>=31){
            if(checkSelfPermission(BLUETOOTH_SCAN)!=0)needed.add(BLUETOOTH_SCAN);
            if(checkSelfPermission(BLUETOOTH_CONNECT)!=0)needed.add(BLUETOOTH_CONNECT);
        }
        if(checkSelfPermission(ACCESS_FINE_LOCATION)!=0){
            needed.add(ACCESS_COARSE_LOCATION);needed.add(ACCESS_FINE_LOCATION);
        }
        if(!needed.isEmpty()){
            if(!ask){geoError("Allow nearby devices and precise location while using Frameport.");return;}
            geoPermission=true;renderGeo();
            requestPermissions(needed.toArray(new String[0]),52);return;
        }
        if(api>=33&&checkSelfPermission(POST_NOTIFICATIONS)!=0&&!prefs.getBoolean("geoAsked",false)){
            prefs.edit().putBoolean("geoAsked",true).apply();
            geoPermission=true;renderGeo();
            requestPermissions(new String[]{POST_NOTIFICATIONS},53);return;
        }
        geoReady=false;
        ble.close();
        LocationShare.active=true;
        LocationShare.message="Starting location sharing…";
        try{
            startForegroundService(new Intent(this,LocationShare.class));renderGeo();
        }catch(RuntimeException e){LocationShare.active=false;geoError("Could not start. Check app permissions.");}
    }
    // View feedback honors the system touch setting without VIBRATE permission.
    private void pulse(int effect){
        if(current==this && visible && web.hasWindowFocus() && prefs.getBoolean("haptics",true))
            web.performHapticFeedback(effect);
    }
    private final class Bridge {
        @JavascriptInterface public boolean hapticsEnabled(){
            return prefs.getBoolean("haptics",true);
        }
        @JavascriptInterface public void setHaptics(boolean enabled){
            prefs.edit().putBoolean("haptics",enabled).apply();
        }
        @JavascriptInterface public void feedback(String kind){
            if(kind==null || !hapticsEnabled())return;
            ui.post(()->{
                switch(kind){
                case "tick": pulse(HapticFeedbackConstants.CLOCK_TICK); break;
                case "tap": pulse(HapticFeedbackConstants.VIRTUAL_KEY); break;
                case "bulk": pulse(HapticFeedbackConstants.CONTEXT_CLICK); break;
                case "on": case "off":
                    pulse(Build.VERSION.SDK_INT<34 ? HapticFeedbackConstants.VIRTUAL_KEY :
                        ("on".equals(kind) ? HapticFeedbackConstants.TOGGLE_ON : HapticFeedbackConstants.TOGGLE_OFF));
                    break;
                case "success":
                    pulse(Build.VERSION.SDK_INT>=30 ? HapticFeedbackConstants.CONFIRM : HapticFeedbackConstants.VIRTUAL_KEY);
                    break;
                case "failure":
                    if(Build.VERSION.SDK_INT>=30) pulse(HapticFeedbackConstants.REJECT);
                    else {
                        pulse(HapticFeedbackConstants.VIRTUAL_KEY);
                        ui.postDelayed(()->pulse(HapticFeedbackConstants.VIRTUAL_KEY),100);
                    }
                    break;
                }
            });
        }
        @JavascriptInterface public String accentPalette(){
            if(Build.VERSION.SDK_INT<31)return "";
            return String.format(java.util.Locale.ROOT,"%06x,%06x,%b",
                getColor(android.R.color.system_accent1_700)&0xffffff,
                getColor(android.R.color.system_accent1_200)&0xffffff,
                prefs.getBoolean("wallpaperAccent",false));
        }
        @JavascriptInterface public void wallpaperAccent(boolean enabled){
            prefs.edit().putBoolean("wallpaperAccent",enabled).apply();
        }
        @JavascriptInterface public void geo(String action,int fixed,boolean diagnostics){
            ui.post(()->{
                if(current!=Main.this)return;
                if("busy".equals(action)){
                    android.widget.Toast.makeText(Main.this,"Finish the current camera task first.",android.widget.Toast.LENGTH_SHORT).show();
                    renderGeo();return;
                }
                if("gallery".equals(action)){
                    if(LocationShare.active){
                        LocationShare.stop(Main.this,"Sharing stopped for gallery");
                        android.widget.Toast.makeText(Main.this,"Location sharing stopped for the gallery",android.widget.Toast.LENGTH_SHORT).show();
                    }
                    return;
                }
                if("copy".equals(action)){
                    String log=LocationShare.report();
                    if(!log.isEmpty())getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("Location diagnostics",log));
                    return;
                }
                if("stop".equals(action)){
                    geoReady=false;
                    LocationShare.stop(Main.this,"Sharing stopped");return;
                }
                if(!LocationShare.active&&!geoPermission&&!geoReady&&Geo.valid(fixed)&&("save".equals(action)||"start".equals(action))){
                    prefs.edit().putInt("geoInterval",fixed).apply();
                    if("start".equals(action)){
                        LocationShare.logging(diagnostics);
                        beginGeo(true);return;
                    }
                }
                renderGeo();
            });
        }
        @JavascriptInterface public void openWifiSettings(){
            ui.post(()->{if(current==Main.this)wifi.showPanel();});
        }
        @JavascriptInterface public boolean canSaveWifi(){return Build.VERSION.SDK_INT>=30;}
        @JavascriptInterface public boolean useOriginalWifi(){return !wifi.useSave();}
        @JavascriptInterface public void chooseOriginalWifi(boolean enabled){
            prefs.edit().putBoolean("originalWifi",enabled).apply();
        }
        @JavascriptInterface public void checkWifi(){
            workers.execute(()->{
                int count=wifi.otherConnections();
                ui.post(()->{if(current==Main.this)web.evaluateJavascript("wifiChecked("+count+")",null);});
            });
        }
        @JavascriptInterface public void appearance(boolean darkMode){
            ui.post(()->{if(current==Main.this)theme(darkMode);});
        }
        @JavascriptInterface public void request(int id,String json){
            workers.execute(()->{
                String result=rpc(1,json);
                ui.post(()->{
                    if(current==Main.this)web.evaluateJavascript("resolveFrame("+id+","+JSONObject.quote(result)+")",null);
                });
            });
        }
        @JavascriptInterface public void awake(boolean on){
            ui.post(()->{if(current==Main.this)web.setKeepScreenOn(on);});
        }
    }
    @Override public void onBackPressed(){
        web.evaluateJavascript("typeof phoneBack==='function'&&phoneBack()",v->{
            if(!"true".equals(v))moveTaskToBack(true);
        });
    }
    @Override protected void onDestroy(){
        if(current==this)current=null;
        ble.close();
        wifi.release();
        web.removeJavascriptInterface("Native");
        web.destroy();
        super.onDestroy();
    }

    private boolean permits(JSONObject q,String... permissions){
        for(String p:permissions) if(checkSelfPermission(p)!=0){
            if(permission!=null){fail(q,"Finish the current permission request first.");return false;}
            permission=q;
            requestPermissions(permissions,51);
            return false;
        }
        return true;
    }
    @Override public void onRequestPermissionsResult(int code,String[] names,int[] results){
        super.onRequestPermissionsResult(code,names,results);
        if(code==52||code==53){
            if(!geoPermission)return;
            geoPermission=false;
            if(!hasWindowFocus()){geoReady=true;renderGeo();}
            else beginGeo(false);
            return;
        }
        JSONObject q=permission;
        permission=null;
        if(q==null)return;
        boolean ok=results.length>0;
        for(int r:results)ok&=r==0;
        if(ok)handle(q);
        else fail(q,"Allow nearby device access in Settings. Android 10–12 can also require precise location for discovery.");
    }
    @Override public void onWindowFocusChanged(boolean focus){
        super.onWindowFocusChanged(focus);
        if(focus&&geoReady&&visible)beginGeo(false);
    }
    @Override protected void onActivityResult(int code,int result,Intent data){
        super.onActivityResult(code,result,data);
        if(code>=7400&&code<=7999){wifi.saveResult(code,result,data);return;}
        files.result(code,result,data);
    }
    private void handle(JSONObject q){
        int api=Build.VERSION.SDK_INT;
        String op=q.optString("Op");
        try{
            switch(op){
                case "copy":
                    getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("Frameport",q.optString("Text")));
                    reply(q);break;
                case "prepareWifi":
                    if(ble.session!=q.optLong("Session")){fail(q,"Bluetooth disconnected.");break;}
                    fastConnect(ble.session);reply(q);break;
                case "wifiReturn":wifi.awaitReturn(q);break;
                case "wifiPerformance":
                    wifi.performance(q.optLong("Session")!=0);reply(q);break;
                case "wifiSignal":wifi.signal(q);break;
                case "linkSample":
                    wifi.sample(q);break;
                case "join":
                    if(api>=33?permits(q,NEARBY_WIFI_DEVICES):permits(q,ACCESS_COARSE_LOCATION,ACCESS_FINE_LOCATION))wifi.join(q);
                    break;
                case "rememberCamera":wifi.remember(q.optLong("Network"));break;
                case "route":wifi.route(q);break;
                case "release":
                    if(permission!=null&&"join".equals(permission.optString("Op")))permission=null;
                    wifi.release();reply(q);break;
                case "wakeMeasure":
                    if(LocationShare.active){send(fields("Key","intervalEnd","Text","Stop location sharing first."));reply(q);break;}
                    if(api>=31?permits(q,BLUETOOTH_SCAN,BLUETOOTH_CONNECT):permits(q,ACCESS_COARSE_LOCATION,ACCESS_FINE_LOCATION)){ble.observe(true);reply(q);}
                    break;
                case "wakeCancel":ble.cancelMeasurement();reply(q);break;
                case "disableDiagnostics":LocationShare.logging(false);renderGeo();ble.disableDiagnostics();break;
                case "wakeSignal":if(ble.session==q.optLong("Session"))ble.signal();break;
                case "galleryReady":if(ble.session==q.optLong("Session"))ble.ready();break;
                case "find":case "findQuick":
                    if(LocationShare.active||geoPermission||geoReady){fail(q,"Stop location sharing before starting another camera task.");break;}
                    if(api>=31?permits(q,BLUETOOTH_SCAN,BLUETOOTH_CONNECT):permits(q,ACCESS_COARSE_LOCATION,ACCESS_FINE_LOCATION))ble.find(q);
                    break;
                case "close":
                    wifi.cancelSetup(q.optLong("Session"));
                    if(ble.session==q.optLong("Session")){wifi.stopPending();wifi.performance(false);}
                    if(permission!=null&&permission.optLong("Session")==q.optLong("Session"))permission=null;
                    if(ble.session==q.optLong("Session")){
                        if("watch".equals(q.optString("Key")))ble.releaseGallery();else ble.close();
                    }
                    break;
                case "wakeBoot":case "wakeReset":case "wakeRegistered":case "connect":case "read":case "write":case "subscribe":case "unsubscribe":ble.operation(q);break;
                default:files.handle(q);
            }
        }catch(Exception e){fail(q,"Android could not complete "+op+" ("+e.getClass().getSimpleName()+"). Check permissions and try again.");}
    }
}
