package app.frameport;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.UUID;
import java.util.Arrays;

public final class AdvertisementTest {
    public static void main(String[] args){
        for(int type:new int[]{6,7,33}){
            UUID id=UUID.fromString(Wake.RED);
            byte[] bytes=ByteBuffer.allocate(32).order(ByteOrder.LITTLE_ENDIAN)
                .put(new byte[]{2,1,6,17,(byte)type}).putLong(id.getLeastSignificantBits())
                .putLong(id.getMostSignificantBits()).put(new byte[]{10,-1,-40,4,1,83,69,67,82,84,0}).array();
            Wake.Record r=new Wake.Record();
            r.parse(bytes);
            if(!r.valid()||!r.verdict().equals("switch OFF")||r.summary().contains("SECRT"))throw new AssertionError(r.summary());
            Wake.Counts c=new Wake.Counts();
            c.matched(r);
            bytes[31]=1;
            Wake.Record on=new Wake.Record();on.parse(bytes);c.matched(on);
            if(!"sleep".equals(on.galleryPath())||!"startup".equals(r.galleryPath()))throw new AssertionError("wrong wake path");
            if(c.on!=1||c.off!=1)throw new AssertionError(c.summary());
            for(int i=0;i<bytes.length;i++){
                Wake.Record cut=new Wake.Record();cut.parse(Arrays.copyOf(bytes,i));
                if(!cut.galleryPath().isEmpty()||cut.valid())throw new AssertionError("truncated");
            }
            r.service(Wake.BOOT,"list");
            if(r.valid())throw new AssertionError("conflicting UUID");
        }
        Wake.Record info=new Wake.Record();
        info.service(Wake.INFO,"list");
        info.data=new byte[]{1,1,2,3,4,5};
        if(info.valid()||!info.verdict().equals("camera information"))throw new AssertionError();
        if(Wake.rank(Wake.RED,2)<=Wake.rank("other",2)||Wake.rank(Wake.RED,0)>=Wake.rank("other",2))throw new AssertionError();
    }
}
