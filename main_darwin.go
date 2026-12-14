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

var webView, mainWindow ID

func showSettings(_ ID, _ SEL, _ ID) {
	openPreferences()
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
	prefsDelegate = delegate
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
	about := msg(sub, "addItemWithTitle:action:keyEquivalent:", str("About Frameport"), sel("frameportAbout:"), str(""))
	msg(about, "setTarget:", delegate)
	msg(sub, "addItem:", msg(cls("NSMenuItem"), "separatorItem"))
	settings := msg(sub, "addItemWithTitle:action:keyEquivalent:", str("Settings…"), sel("openFrameportSettings:"), str(","))
	msg(settings, "setTarget:", delegate)
	msg(sub, "addItem:", msg(cls("NSMenuItem"), "separatorItem"))
	msg(sub, "addItemWithTitle:action:keyEquivalent:", str("Quit Frameport"), sel("terminate:"), str("q"))
	msg(item, "setSubmenu:", sub)
	fileItem := msg(menu, "addItemWithTitle:action:keyEquivalent:", str("File"), SEL(0), str(""))
	fileMenu := msg(msg(cls("NSMenu"), "alloc"), "initWithTitle:", str("File"))
	msg(fileMenu, "addItemWithTitle:action:keyEquivalent:", str("Close Window"), sel("performClose:"), str("w"))
	msg(fileItem, "setSubmenu:", fileMenu)
	msg(app, "setMainMenu:", menu)
	address := serve()
	applyAppAppearance = func() {
		if followSystem.Load() {
			msg(app, "setAppearance:", ID(0))
			return
		}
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
	mainWindow = win
	prefsURL = address
	config := msg(cls("WKWebViewConfiguration"), "new")
	msg(msg(config, "userContentController"), "addScriptMessageHandler:name:", delegate, str("frameportSettings"))
	view := msg(msg(cls("WKWebView"), "alloc"), "initWithFrame:configuration:", bounds, config)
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
