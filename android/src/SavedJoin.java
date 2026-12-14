package app.frameport;

// Decisions are independent of the Android activity lifecycle. A saved
// profile is a credential, not evidence of an active Wi-Fi connection.
final class SavedJoin {
    static boolean recent(long handle,long remembered,int boot,int savedBoot,long age){
        return handle!=0&&remembered==handle&&boot>=0&&boot==savedBoot&&age>=0&&age<3600000;
    }

    static String identify(String reported,String target,boolean validated,boolean verified,
                           boolean appeared,boolean explicit){
        if(validated)return null;
        if(reported!=null&&!reported.isEmpty()&&!"<unknown ssid>".equalsIgnoreCase(reported)
                &&!"\"<unknown ssid>\"".equalsIgnoreCase(reported)){
            return reported.equals(target)||reported.equals("\""+target+"\"")?"camera SSID":null;
        }
        if(verified)return "verified session";
        if(appeared)return "new route";
        return explicit?"manual selection":null;
    }

    enum Step { WAIT, CONNECT, REQUEST, PANEL, MANUAL }
    static Step next(boolean candidate,int others,boolean existing,boolean assisted,long elapsed){
        if(candidate&&others==0)return Step.CONNECT;
        if(elapsed>=18000)return Step.MANUAL;
        if(existing&&!assisted&&elapsed>=4500){
            if(!candidate&&others==0)return Step.REQUEST;
            if(others>0)return Step.PANEL;
        }
        return Step.WAIT;
    }
}
