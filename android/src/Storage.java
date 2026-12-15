package app.frameport;

import android.app.*;
import android.content.*;
import android.database.Cursor;
import android.net.Uri;
import android.os.Environment;
import android.provider.*;
import android.webkit.MimeTypeMap;
import org.json.JSONObject;
import java.io.*;
import java.util.Locale;
import static app.frameport.Main.*;

final class Storage {
    private static final int PICK=72;
    private static final int ACCESS=Intent.FLAG_GRANT_READ_URI_PERMISSION|Intent.FLAG_GRANT_WRITE_URI_PERMISSION;
    private static final String DEFAULT="Downloads/Frameport";
    private final Main app;
    private final ContentResolver resolver;
    private JSONObject pending;

    Storage(Main a){app=a;resolver=a.getContentResolver();}
    private Uri tree(){
        String s=app.prefs.getString("folder","");
        return s.isEmpty()?null:Uri.parse(s);
    }
    private Uri root(Uri tree){
        return DocumentsContract.buildDocumentUriUsingTree(tree,DocumentsContract.getTreeDocumentId(tree));
    }
    private String name(Uri doc,String fallback){
        try(Cursor c=resolver.query(doc,new String[]{OpenableColumns.DISPLAY_NAME},null,null,null)){
            if(c!=null&&c.moveToFirst()&&!c.isNull(0))return c.getString(0);
        }catch(RuntimeException ignored){}
        return fallback;
    }
    private String label(){return app.prefs.getString("label",DEFAULT);}
    private void pick(JSONObject q,Intent i){
        if(pending!=null){fail(q,"Finish choosing a file first.");return;}
        pending=q;
        try{app.startActivityForResult(i,PICK);}
        catch(RuntimeException unavailable){pending=null;fail(q,"No Android document picker available.");}
    }
    void handle(JSONObject q){
        switch(q.optString("Op")){
            case "destination":reply(q,"Text",label());break;
            case "show":
                Uri t=tree();
                if(t==null)app.startActivity(new Intent(DownloadManager.ACTION_VIEW_DOWNLOADS));
                else app.startActivity(new Intent(Intent.ACTION_VIEW).setDataAndType(root(t),DocumentsContract.Document.MIME_TYPE_DIR)
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION));
                reply(q);break;
            case "downloads":setDestination(q,null,0);break;
            case "choose":
                pick(q,new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)
                    .addFlags(ACCESS|Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION));
                break;
            case "openBackup":
                pick(q,new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*"));break;
            case "export":
                pick(q,new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                    .setType("application/octet-stream").putExtra(Intent.EXTRA_TITLE,q.optString("Text")));break;
            case "save":disk.execute(()->save(q));break;
            default:fail(q,"Unsupported Android command.");
        }
    }
    private void setDestination(JSONObject q,Uri uri,int flags){
        try{
            Uri old=tree();
            if(uri!=null){
                if((flags&ACCESS)!=ACCESS)throw new SecurityException();
                resolver.takePersistableUriPermission(uri,ACCESS);
            }
            String title=uri==null?DEFAULT:name(root(uri),"Selected folder");
            app.prefs.edit().putString("folder",uri==null?"":uri.toString()).putString("label",title).apply();
            if(old!=null&&!old.equals(uri))try{resolver.releasePersistableUriPermission(old,ACCESS);}catch(RuntimeException ignored){}
            reply(q,"Text",title);
        }catch(RuntimeException e){fail(q,"Please select a writable folder.");}
    }
    void result(int code,int result,Intent data){
        if(code!=PICK||pending==null)return;
        JSONObject q=pending;
        pending=null;
        String op=q.optString("Op");
        if(result!=Activity.RESULT_OK||data==null||data.getData()==null){
            reply(q,"Text",op.equals("choose")?label():"");return;
        }
        Uri uri=data.getData();
        if(!"content".equals(uri.getScheme())){fail(q,"Select an Android document.");return;}
        if("choose".equals(op)){setDestination(q,uri,data.getFlags());return;}
        disk.execute(()->{
            File copy=null;
            try{
                if("export".equals(op)){
                    write(new File(q.optString("Key")),uri);
                    reply(q,"Text","Backup exported.");return;
                }
                copy=new File(app.getFilesDir(),"incoming");
                try(InputStream in=resolver.openInputStream(uri);OutputStream out=new FileOutputStream(copy)){
                    transfer(in,out,6*1024L*1024);
                }
                reply(q,"Text",copy.getAbsolutePath());
            }catch(Exception e){
                if(copy!=null)copy.delete();
                fail(q,"Couldn’t transfer the document. Check its size and permissions.");
            }
        });
    }
    private long transfer(InputStream in,OutputStream out,long limit)throws IOException{
        byte[] buffer=new byte[131072];
        long count=0;
        for(int n;(n=in.read(buffer))!=-1;){
            count+=n;
            if(count>limit)throw new IOException();
            out.write(buffer,0,n);
        }
        return count;
    }
    private void write(File source,Uri to)throws IOException{
        long size=source.length();
        try(InputStream in=new FileInputStream(source);OutputStream out=resolver.openOutputStream(to,"wt")){
            if(size==0||transfer(in,out,size)!=size)throw new IOException();
        }
    }
    private Uri subfolder(Uri parent,String part) throws IOException {
        Uri children=DocumentsContract.buildChildDocumentsUriUsingTree(parent,DocumentsContract.getDocumentId(parent));
        String[] fields={DocumentsContract.Document.COLUMN_DOCUMENT_ID,DocumentsContract.Document.COLUMN_DISPLAY_NAME,DocumentsContract.Document.COLUMN_MIME_TYPE};
        try(Cursor c=resolver.query(children,fields,null,null,null)){
            if(c==null)throw new IOException();
            while(c.moveToNext())if(part.equals(c.getString(1))){
                if(!DocumentsContract.Document.MIME_TYPE_DIR.equals(c.getString(2)))throw new IOException();
                return DocumentsContract.buildDocumentUriUsingTree(parent,c.getString(0));
            }
        }
        Uri dir=DocumentsContract.createDocument(resolver,parent,DocumentsContract.Document.MIME_TYPE_DIR,part);
        if(dir==null)throw new IOException();
        return dir;
    }
    private void save(JSONObject q){
        String title=q.optString("Text");
        Uri t=tree(),doc=null;
        try{
            File temp=new File(q.optString("Key"));
            String ext=title.substring(title.lastIndexOf('.')+1).toLowerCase(Locale.ROOT);
            String mime=MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext);
            if(mime==null)mime="application/octet-stream";
            String day=q.optString("Host","");
            if(!day.isEmpty()&&!day.matches("[0-9]{4}-[0-9]{2}-[0-9]{2}"))throw new IOException();
            String suffix=day.isEmpty()?"":day.substring(0,4)+"/"+day+"/";
            if(t!=null){
                Uri dir=root(t);
                if(!day.isEmpty())dir=subfolder(subfolder(dir,day.substring(0,4)),day);
                doc=DocumentsContract.createDocument(resolver,dir,mime,title);
            }
            else{
                ContentValues values=new ContentValues();
                values.put(MediaStore.MediaColumns.DISPLAY_NAME,title);
                values.put(MediaStore.MediaColumns.MIME_TYPE,mime);
                values.put(MediaStore.MediaColumns.RELATIVE_PATH,Environment.DIRECTORY_DOWNLOADS+"/Frameport/"+suffix);
                values.put(MediaStore.MediaColumns.IS_PENDING,1);
                doc=resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI,values);
            }
            if(doc==null)throw new IOException();
            write(temp,doc);
            if(t==null){
                ContentValues values=new ContentValues();
                values.put(MediaStore.MediaColumns.IS_PENDING,0);
                if(resolver.update(doc,values,null,null)!=1)throw new IOException();
            }
            reply(q,"Text",name(doc,title),"Key",t==null?"Downloads":"chosen folder");
        }catch(Exception e){
            if(doc!=null)try{
                if(t==null)resolver.delete(doc,null,null);
                else DocumentsContract.deleteDocument(resolver,doc);
            }catch(Exception ignored){}
            fail(q,"Photo could not be saved. Check free space and folder permissions.");
        }
    }
}
