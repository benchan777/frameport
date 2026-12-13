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

var webView ID

func showSettings(_ ID, _ SEL, _ ID) {
	if webView != 0 {
		msg(webView, "evaluateJavaScript:completionHandler:", str("window.openSettings && window.openSettings()"), ID(0))
	}
}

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
	settings := msg(sub, "addItemWithTitle:action:keyEquivalent:", str("Settings…"), sel("openFrameportSettings:"), str(","))
	msg(settings, "setTarget:", delegate)
	msg(sub, "addItem:", msg(cls("NSMenuItem"), "separatorItem"))
	msg(sub, "addItemWithTitle:action:keyEquivalent:", str("Quit Frameport"), sel("terminate:"), str("q"))
	msg(item, "setSubmenu:", sub)
	msg(app, "setMainMenu:", menu)
	address := serve()
	applyAppAppearance = func() {
		name := "NSAppearanceNameAqua"
		if darkMode.Load() {
			name = "NSAppearanceNameDarkAqua"
		}
		appearance := msg(cls("NSAppearance"), "appearanceNamed:", str(name))
		if appearance != 0 {
			msg(app, "setAppearance:", appearance)
		}
	}
	applyAppAppearance()
	bounds := rect{0, 0, 1024, 716}
	win := msg(msg(cls("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", bounds, 15, 2, false)
	msg(win, "setDelegate:", delegate)
	msg(win, "setTitle:", str("Frameport"))
	view := msg(msg(cls("WKWebView"), "alloc"), "initWithFrame:configuration:", bounds, msg(cls("WKWebViewConfiguration"), "new"))
	webView = view
	msg(win, "setContentView:", view)
	url := msg(cls("NSURL"), "URLWithString:", str(address))
	msg(view, "loadRequest:", msg(cls("NSURLRequest"), "requestWithURL:", url))
	// Keep the autosave name stable across app updates. Let AppKit adjust the
	// saved frame for display changes before showing the window.
	frameName := str("FrameportMainWindow")
	if !objc.Send[bool](win, sel("setFrameUsingName:"), frameName) || msg(win, "screen") == 0 {
		msg(win, "center")
	}
	msg(win, "setFrameAutosaveName:", frameName)
	msg(win, "makeKeyAndOrderFront:", ID(0))
	msg(app, "activateIgnoringOtherApps:", true)
	msg(app, "run")
}
