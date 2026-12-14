package app.frameport;

import android.app.PendingIntent;
import android.content.Intent;
import android.os.Build;
import android.service.quicksettings.Tile;
import android.service.quicksettings.TileService;

public final class LocationTile extends TileService {
    private static LocationTile listening;
    // Main is exported. Only accept starts issued by a tap in this process.
    private static String token;
    static boolean consume(Intent intent){
        if(token==null || !token.equals(intent.getAction()))return false;
        token=null;
        return true;
    }
    static void refresh(){
        if(listening==null)return;
        Tile tile=listening.getQsTile();
        if(tile==null)return;
        boolean active=LocationShare.active;
        String state=active?(LocationShare.message.startsWith("X-E5 ·")?"Sharing":LocationShare.message):"Off";
        tile.setState(active?Tile.STATE_ACTIVE:Tile.STATE_INACTIVE);
        tile.setSubtitle(state);
        tile.setContentDescription("Frameport GPS · "+state);
        tile.updateTile();
    }
    @Override public void onStartListening(){listening=this;refresh();}
    @Override public void onStopListening(){if(listening==this)listening=null;}
    @Override public void onDestroy(){if(listening==this)listening=null;super.onDestroy();}
    @Override public void onClick(){
        if(LocationShare.active){
            LocationShare.stop(this,"Sharing stopped");
            return;
        }
        if(isLocked())unlockAndRun(this::open);else open();
    }
    @SuppressWarnings("deprecation")
    private void open(){
        if(LocationShare.active)return;
        token=java.util.UUID.randomUUID().toString();
        Intent i=new Intent(this,Main.class).setAction(token).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        if(Build.VERSION.SDK_INT>=34){
            startActivityAndCollapse(PendingIntent.getActivity(this,421,i,
                PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_ONE_SHOT));
        }else startActivityAndCollapse(i);
    }
}
