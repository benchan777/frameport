package app.frameport;

import static app.frameport.SavedJoin.*;
import static app.frameport.SavedJoin.Step.*;

// Run with a JDK, without a connected phone.
public final class SavedJoinTest {
    private static void check(boolean result){
        if(!result)throw new AssertionError();
    }
    public static void main(String[] args){
        String name="FUJIFILM-X-E5";
        check(identify("\""+name+"\"",name,false,false,false,false)!=null);
        check(identify("other",name,false,true,true,true)==null);
        check(identify(null,name,true,false,true,true)==null);
        check(identify("<unknown ssid>",name,false,false,false,false)==null);
        check(identify("<unknown ssid>",name,false,true,false,false)!=null);
        check(identify(null,name,false,false,true,false)!=null);
        check(identify(null,name,false,false,false,true)!=null);
        check(recent(47,47,5,5,60000));
        check(!recent(48,47,5,5,100));
        check(!recent(47,47,6,5,100));
        check(!recent(47,47,-1,-1,100));
        check(!recent(47,47,5,5,3600000));
        check(!recent(47,47,5,5,-10));
        check(next(true,0,true,false,0)==CONNECT);
        check(next(false,1,false,false,5000)==WAIT);
        check(next(false,1,true,false,4300)==WAIT);
        check(next(false,1,true,false,4500)==PANEL);
        check(next(false,0,true,false,4500)==REQUEST);
        check(next(false,-1,true,false,4500)==WAIT);
        check(next(true,1,true,false,5000)==PANEL);
        check(next(false,0,true,true,8500)==WAIT);
        check(next(true,1,true,true,10500)==WAIT);
        check(next(true,0,true,true,12000)==CONNECT);
        check(next(true,0,false,false,14500)==CONNECT);
        check(next(false,1,true,true,18000)==MANUAL);
        System.out.println("Saved Wi-Fi recognition, session lifetime and reconnect decisions passed");
    }
}
