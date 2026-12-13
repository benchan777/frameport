package main

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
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
func init() { runtime.LockOSThread() }

type rect struct{ X, Y, W, H float64 }

func main() {
	for _, s := range []string{"Cocoa", "WebKit", "CoreBluetooth"} {
		if _, e := purego.Dlopen("/System/Library/Frameworks/"+s+".framework/"+s, purego.RTLD_GLOBAL|purego.RTLD_LAZY); e != nil {
			panic(e)
		}
	}
	msg(cls("NSAutoreleasePool"), "new")
	app := msg(cls("NSApplication"), "sharedApplication")
	msg(app, "setActivationPolicy:", 0)
	delegate := makeDelegate()
	msg(app, "setDelegate:", delegate)
	bluetooth = func(s string) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		pool := msg(cls("NSAutoreleasePool"), "new")
		msg(delegate, "performSelectorOnMainThread:withObject:waitUntilDone:", sel("radioAction:"), str(s), true)
		msg(pool, "drain")
	}
	menu := msg(cls("NSMenu"), "new")
	item := msg(menu, "addItemWithTitle:action:keyEquivalent:", str("Frameport"), SEL(0), str(""))
	sub := msg(cls("NSMenu"), "new")
	msg(sub, "addItemWithTitle:action:keyEquivalent:", str("Quit Frameport"), sel("terminate:"), str("q"))
	msg(item, "setSubmenu:", sub)
	msg(app, "setMainMenu:", menu)
	bounds := rect{0, 0, 1024, 716}
	win := msg(msg(cls("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", bounds, 15, 2, false)
	msg(win, "setTitle:", str("Frameport"))
	view := msg(msg(cls("WKWebView"), "alloc"), "initWithFrame:configuration:", bounds, msg(cls("WKWebViewConfiguration"), "new"))
	msg(win, "setContentView:", view)
	url := msg(cls("NSURL"), "URLWithString:", str(serve()))
	msg(view, "loadRequest:", msg(cls("NSURLRequest"), "requestWithURL:", url))
	msg(win, "center")
	msg(win, "makeKeyAndOrderFront:", ID(0))
	msg(app, "activateIgnoringOtherApps:", true)
	msg(app, "run")
}
