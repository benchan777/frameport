package main

import "C"
import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"os"
	"path/filepath"
	"runtime"
)

type ID = objc.ID
type SEL = objc.SEL

var sel = objc.RegisterName

func cls(n string) ID                 { return ID(objc.GetClass(n)) }
func msg(x ID, s string, a ...any) ID { return x.Send(sel(s), a...) }
func str(s string) ID                 { return msg(cls("NSString"), "stringWithUTF8String:", s) }
func text(x ID) string {
	if x == 0 {
		return ""
	}
	return objc.Send[string](x, sel("UTF8String"))
}
func main() {}

//export FPStart
func FPStart() {
	home, err := os.UserHomeDir()
	if err != nil {
		panic(err)
	}
	initFolder(home)
	thumbDir = filepath.Join(home, "Library", "Caches", "local.frameport.camera", "Thumbnails")
	loadAppearance()
	loadConnections()
	galleryWakeLog = wakeReport
	for _, s := range []string{"Cocoa", "CoreBluetooth"} {
		if _, e := purego.Dlopen("/System/Library/Frameworks/"+s+".framework/"+s, purego.RTLD_GLOBAL|purego.RTLD_LAZY); e != nil {
			panic(e)
		}
	}
	delegate := makeDelegate()
	bluetooth = func(s string) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		msg(delegate, "performSelectorOnMainThread:withObject:waitUntilDone:", sel("radioAction:"), str(s), true)
		msg(pool, "drain")
	}
}

//export FPQuit
func FPQuit() C.int {
	if currentPhoto.Load() != nil {
		return 0
	}
	return C.int(shouldQuit(0, 0, 0))
}

//export FPRequest
func FPRequest(input *C.char, output **C.uchar, length *C.int) *C.char {
	var image []byte
	response := nativeResponse(C.GoString(input), &image)
	*output = nil
	*length = C.int(len(image))
	if len(image) > 0 {
		*output = (*C.uchar)(C.CBytes(image))
	}
	return C.CString(response)
}

func chooseBackupFile(export bool) string {
	var panel ID
	if export {
		panel = msg(cls("NSSavePanel"), "savePanel")
		msg(panel, "setNameFieldStringValue:", str("X-E5 Backup.fpbackup"))
		msg(panel, "setCanCreateDirectories:", true)
		msg(panel, "setTitle:", str("Export Backup"))
		msg(panel, "setMessage:", str("Choose a new filename. Existing backups are never overwritten."))
	} else {
		panel = msg(cls("NSOpenPanel"), "openPanel")
		msg(panel, "setCanChooseDirectories:", false)
		msg(panel, "setAllowsMultipleSelection:", false)
		msg(panel, "setPrompt:", str("Import"))
	}
	msg(panel, "setAllowedFileTypes:", msg(cls("NSArray"), "arrayWithObject:", str("fpbackup")))
	if msg(panel, "runModal") == 1 {
		return text(msg(msg(panel, "URL"), "path"))
	}
	return ""
}
