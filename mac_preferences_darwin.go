package main

import (
	"encoding/json"
	"github.com/ebitengine/purego/objc"
)

// AppKit owns the windows for the lifetime of the app. All calls here run on
// the main thread. Only the local gallery page can update preference controls.
var prefsDelegate, prefsWin, prefsBar, aboutWin ID
var prefsURL, currentPane string
var paneNames = []string{"General", "Storage", "Advanced"}
var paneHeights = map[string]float64{"General": 264, "Storage": 284, "Advanced": 462}
var controls map[string]ID

var logWindow, logText ID
var reportNames = []string{"Bluetooth wake", "Wi-Fi connection", "Gallery", "Photo transfer", "Camera stats", "Backup & Restore"}

type preferenceState struct {
	Report, Command                                                     string
	ReportIndex                                                         int
	Pane, Theme, Folder, Cache, Result, Notice                          string
	Open, Working, Gallery, Restore, Logs, Busy, Blocked, Running, Copy bool
}

func addPreferenceMethods(m map[string]any) {
	m["frameportAbout:"] = showAbout
	m["toolbarAllowedItemIdentifiers:"] = paneIdentifiers
	m["toolbarDefaultItemIdentifiers:"] = paneIdentifiers
	m["toolbarSelectableItemIdentifiers:"] = paneIdentifiers
	m["toolbar:itemForItemIdentifier:willBeInsertedIntoToolbar:"] = paneItem
	m["switchPane:"] = func(_ ID, _ SEL, item ID) { selectPane(text(msg(item, "itemIdentifier"))) }
	m["preferenceAction:"] = preferenceAction
	m["userContentController:didReceiveScriptMessage:"] = preferenceMessage
	m["windowWillClose:"] = func(_ ID, _ SEL, n ID) {
		if msg(n, "object") == mainWindow {
			if logWindow != 0 {
				msg(logWindow, "close")
			}
			if prefsWin != 0 {
				msg(prefsWin, "close")
			}
			if aboutWin != 0 {
				msg(aboutWin, "close")
			}
		} else if msg(n, "object") == prefsWin && prefsWin != 0 {
			prefCommand("")
			currentPane = ""
		}
	}
}
func prefCommand(op string) {
	data, _ := json.Marshal(op)
	msg(webView, "evaluateJavaScript:completionHandler:", str("window.macPreferences && window.macPreferences("+string(data)+")"), ID(0))
}
func paneIdentifiers(_ ID, _ SEL, _ ID) ID {
	a := msg(cls("NSMutableArray"), "array")
	for _, name := range paneNames {
		msg(a, "addObject:", str(name))
	}
	return a
}
func paneItem(_ ID, _ SEL, _ ID, identifier ID, _ bool) ID {
	name := text(identifier)
	symbol := map[string]string{"General": "gearshape", "Storage": "internaldrive", "Advanced": "slider.horizontal.3"}[name]
	if symbol == "" {
		return 0
	}
	item := msg(msg(cls("NSToolbarItem"), "alloc"), "initWithItemIdentifier:", identifier)
	msg(item, "setLabel:", identifier)
	msg(item, "setImage:", msg(cls("NSImage"), "imageWithSystemSymbolName:accessibilityDescription:", str(symbol), identifier))
	msg(item, "setTarget:", prefsDelegate)
	msg(item, "setAction:", sel("switchPane:"))
	return msg(item, "autorelease")
}
func auxiliary(title string, w, h float64) ID {
	win := msg(msg(cls("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", rect{0, 0, w, h}, 3, 2, false)
	msg(win, "setReleasedWhenClosed:", false)
	msg(win, "setTitle:", str(title))
	msg(win, "setExcludedFromWindowsMenu:", true)
	msg(win, "center")
	return win
}
func openPreferences() {
	if prefsWin == 0 {
		prefsWin = auxiliary("Settings", 504, paneHeights["General"])
		msg(prefsWin, "setDelegate:", prefsDelegate)
		prefsBar = msg(msg(cls("NSToolbar"), "alloc"), "initWithIdentifier:", str("FrameportPreferences"))
		msg(prefsBar, "setDisplayMode:", 1)
		msg(prefsBar, "setDelegate:", prefsDelegate)
		msg(prefsWin, "setToolbarStyle:", 3)
		msg(prefsWin, "setToolbar:", prefsBar)
	}
	defaults := msg(cls("NSUserDefaults"), "standardUserDefaults")
	pane := text(msg(defaults, "stringForKey:", str("FrameportSettingsPane")))
	if paneHeights[pane] == 0 {
		pane = "General"
	}
	selectPane(pane)
	msg(prefsWin, "makeKeyAndOrderFront:", ID(0))
}

type contentSize struct{ Width, Height float64 }

func macLabel(view ID, value string, r rect, heading bool) ID {
	l := msg(cls("NSTextField"), "wrappingLabelWithString:", str(value))
	msg(l, "setFrame:", r)
	if heading {
		msg(l, "setFont:", msg(cls("NSFont"), "boldSystemFontOfSize:", float64(13)))
	} else {
		msg(l, "setTextColor:", msg(cls("NSColor"), "secondaryLabelColor"))
		msg(l, "setFont:", msg(cls("NSFont"), "systemFontOfSize:", float64(12)))
	}
	msg(view, "addSubview:", l)
	return l
}
func macButton(view ID, title, op string, r rect, check bool) ID {
	factory := "buttonWithTitle:target:action:"
	if check {
		factory = "checkboxWithTitle:target:action:"
	}
	b := msg(cls("NSButton"), factory, str(title), prefsDelegate, sel("preferenceAction:"))
	msg(b, "setIdentifier:", str(op))
	msg(b, "setFrame:", r)
	msg(view, "addSubview:", b)
	return b
}
func selectPane(name string) {
	h := paneHeights[name]
	if h == 0 {
		return
	}
	if currentPane == name {
		prefCommand(name)
		return
	}
	currentPane = name
	msg(msg(cls("NSUserDefaults"), "standardUserDefaults"), "setObject:forKey:", str(name), str("FrameportSettingsPane"))
	msg(prefsBar, "setSelectedItemIdentifier:", str(name))
	msg(prefsWin, "setTitle:", str(name))
	msg(prefsWin, "setContentSize:", contentSize{504, h})
	view := msg(msg(cls("NSView"), "alloc"), "initWithFrame:", rect{0, 0, 504, h})
	msg(prefsWin, "setContentView:", view)
	msg(view, "release")
	controls = make(map[string]ID)
	row := func(y, height float64) rect { return rect{26, h - y - height, 452, height} }
	heading := func(s string, y float64) { macLabel(view, s, row(y, 20), true) }
	hint := func(s string, y float64) { macLabel(view, s, row(y, 38), false) }
	button := func(op, title string, x, y, w float64) {
		controls[op] = macButton(view, title, op, rect{x, h - y - 32, w, 32}, false)
	}
	check := func(op, title string, y float64) {
		controls[op] = macButton(view, title, op, row(y, 22), true)
	}
	switch name {
	case "General":
		heading("Appearance", 20)
		seg := msg(msg(cls("NSSegmentedControl"), "alloc"), "initWithFrame:", rect{166, h - 47, 312, 32})
		msg(seg, "setSegmentCount:", 3)
		for i, t := range []string{"Light", "Dark", "Auto"} {
			msg(seg, "setLabel:forSegment:", str(t), i)
			msg(seg, "setWidth:forSegment:", float64(98), i)
		}
		msg(seg, "setAccessibilityLabel:", str("Appearance"))
		msg(seg, "setTarget:", prefsDelegate)
		msg(seg, "setAction:", sel("preferenceAction:"))
		msg(view, "addSubview:", seg)
		msg(seg, "release")
		controls["theme"] = seg
		hint("Auto follows the appearance of your Mac.", 51)
		heading("Camera connection", 94)
		check("autoGallery", "Open gallery automatically", 121)
		hint("Load previews once Frameport verifies the camera network.", 147)
		check("restore", "Restore previous Wi-Fi", 176)
		hint("Ask macOS to rejoin your previous network on disconnect or quit.", 202)
	case "Storage":
		heading("Import destination", 20)
		controls["folder"] = macLabel(view, "", row(46, 38), false)
		msg(controls["folder"], "setLineBreakMode:", 5)
		button("choose", "Choose Folder…", 20, 83, 148)
		button("show", "Show in Finder", 170, 83, 142)
		controls["cache"] = macLabel(view, "Thumbnail cache", row(144, 22), true)
		hint("Clearing previews keeps your imported photos.", 169)
		button("clearThumbs", "Clear Thumbnail Cache", 20, 201, 202)
	case "Advanced":
		check("diagnosticLogging", "Record diagnostics", 20)
		hint("Enable before connecting. Troubleshooting logs stay in memory until replaced or you quit. Copies you save separately can remain.", 48)
		heading("Diagnostics", 94)
		picker := msg(msg(cls("NSPopUpButton"), "alloc"), "initWithFrame:pullsDown:", rect{20, h - 154, 220, 32}, false)
		for _, name := range reportNames {
			msg(picker, "addItemWithTitle:", str(name))
		}
		msg(picker, "setAccessibilityLabel:", str("Diagnostic report"))
		msg(view, "addSubview:", picker)
		msg(picker, "release")
		controls["picker"] = picker
		button("viewLog", "View Log", 244, 122, 110)
		button("copyLog", "Copy Log", 360, 122, 120)
		heading("Bluetooth interval test", 181)
		hint("Leave the paired X-E5 off with Connect While Power Off enabled. This test listens for 60 seconds without waking the camera.", 207)
		button("measure", "Measure Interval", 20, 252, 164)
		button("copyInterval", "Copy Interval Log", 190, 252, 164)
		controls["result"] = macLabel(view, "", row(295, 124), false)
		msg(controls["result"], "setSelectable:", true)
	}
	for _, c := range controls {
		if objc.Send[bool](c, sel("isKindOfClass:"), cls("NSControl")) {
			msg(c, "setEnabled:", false)
		}
	}
	controls["notice"] = macLabel(view, "", rect{26, 4, 452, 32}, false)
	msg(prefsWin, "recalculateKeyViewLoop")
	prefCommand(name)
}
func preferenceMessage(_ ID, _ SEL, _ ID, message ID) {
	if msg(message, "webView") != webView || !objc.Send[bool](msg(message, "frameInfo"), sel("isMainFrame")) || text(msg(msg(webView, "URL"), "absoluteString")) != prefsURL {
		return
	}
	body := msg(message, "body")
	if !objc.Send[bool](body, sel("isKindOfClass:"), cls("NSString")) {
		return
	}
	var s preferenceState
	if json.Unmarshal([]byte(text(body)), &s) != nil {
		return
	}
	if s.Pane == "ready" {
		if currentPane != "" {
			prefCommand(currentPane)
		}
		return
	}
	if s.Open {
		openPreferences()
		return
	}
	if s.Pane != currentPane || currentPane == "" {
		return
	}
	if s.Command != "" {
		if currentPane == "Advanced" && !diagnosticsOff.Load() && s.ReportIndex >= 0 && s.ReportIndex < len(reportNames) && s.Report != "" {
			switch s.Command {
			case "viewLog":
				showDiagnosticLog(reportNames[s.ReportIndex], s.Report)
			case "copyLog":
				board := msg(cls("NSPasteboard"), "generalPasteboard")
				msg(board, "clearContents")
				ok := objc.Send[bool](board, sel("setString:forType:"), str(s.Report), str("public.utf8-plain-text"))
				result := "Could not copy the report."
				if ok {
					result = reportNames[s.ReportIndex] + " log copied."
				}
				msg(controls["notice"], "setStringValue:", str(result))
			}
		}
		return
	}
	for _, c := range controls {
		msg(c, "setEnabled:", !s.Working)
	}
	label := func(key, value string) {
		l := controls[key]
		msg(l, "setStringValue:", str(value))
		msg(l, "setToolTip:", str(value))
	}
	label("notice", s.Notice)
	switch currentPane {
	case "General":
		msg(controls["theme"], "setSelectedSegment:", map[string]int{"dark": 1, "auto": 2}[s.Theme])
		msg(controls["autoGallery"], "setState:", s.Gallery)
		msg(controls["restore"], "setState:", s.Restore)
	case "Storage":
		label("folder", s.Folder)
		label("cache", s.Cache)
		msg(controls["choose"], "setEnabled:", !s.Working && !s.Busy)
	case "Advanced":
		msg(controls["diagnosticLogging"], "setState:", s.Logs)
		for _, key := range []string{"picker", "viewLog", "copyLog"} {
			msg(controls[key], "setEnabled:", s.Logs && !s.Working)
		}
		if !s.Logs && logWindow != 0 {
			msg(logWindow, "close")
		}
		title := "Measure Interval"
		if s.Running {
			title = "Cancel Test"
		} else if s.Blocked && s.Result == "" {
			s.Result = "End the current camera session before measuring."
		}
		msg(controls["measure"], "setTitle:", str(title))
		msg(controls["measure"], "setEnabled:", !s.Working && (s.Running || !s.Blocked))
		msg(controls["copyInterval"], "setEnabled:", !s.Working && s.Copy && !s.Running)
		label("result", s.Result)
	}
}
func preferenceAction(_ ID, _ SEL, sender ID) {
	if sender == controls["theme"] {
		i := int(msg(sender, "selectedSegment"))
		if i >= 0 && i < 3 {
			prefCommand([]string{"light", "dark", "auto"}[i])
		}
		return
	}
	op := text(msg(sender, "identifier"))
	switch op {
	case "viewLog", "copyLog":
		if currentPane == "Advanced" && controls[op] == sender {
			i := int(msg(controls["picker"], "indexOfSelectedItem"))
			if i >= 0 && i < len(reportNames) {
				prefCommand(op + string(rune('0'+i)))
			}
		}
	case "repository":
		msg(msg(cls("NSWorkspace"), "sharedWorkspace"), "openURL:", msg(cls("NSURL"), "URLWithString:", str("https://github.com/benchan777/frameport")))
	case "licenses":
		url := msg(msg(cls("NSBundle"), "mainBundle"), "URLForResource:withExtension:", str("Notices"), str("txt"))
		if url != 0 {
			msg(msg(cls("NSWorkspace"), "sharedWorkspace"), "openURL:", url)
		}
	default:
		if controls[op] == sender {
			prefCommand(op)
		}
	}
}
func showAbout(_ ID, _ SEL, _ ID) {
	if aboutWin == 0 {
		aboutWin = auxiliary("About Frameport", 414, 300)
		v := msg(aboutWin, "contentView")
		icon := msg(cls("NSImageView"), "imageViewWithImage:", msg(msg(cls("NSApplication"), "sharedApplication"), "applicationIconImage"))
		msg(icon, "setFrame:", rect{143, 155, 128, 128})
		msg(v, "addSubview:", icon)
		title := macLabel(v, "Frameport", rect{12, 120, 390, 30}, true)
		msg(title, "setFont:", msg(cls("NSFont"), "boldSystemFontOfSize:", float64(22)))
		info := macLabel(v, "Version "+appVersion+"  ·  Fujifilm X-E5", rect{12, 98, 390, 20}, false)
		credit := macLabel(v, "Independent software, unaffiliated with Fujifilm.", rect{12, 72, 390, 20}, false)
		for _, l := range []ID{title, info, credit} {
			msg(l, "setAlignment:", 2)
		}
		macButton(v, "GitHub", "repository", rect{30, 22, 100, 32}, false)
		macButton(v, "Acknowledgements & Licenses", "licenses", rect{132, 22, 252, 32}, false)
	}
	msg(aboutWin, "makeKeyAndOrderFront:", ID(0))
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

func showDiagnosticLog(name, report string) {
	if logWindow == 0 {
		logWindow = auxiliary("Diagnostics", 700, 460)
		msg(logWindow, "setDelegate:", prefsDelegate)
		scroll := msg(cls("NSTextView"), "scrollableTextView")
		msg(scroll, "setFrame:", rect{0, 0, 700, 460})
		msg(msg(logWindow, "contentView"), "addSubview:", scroll)
		logText = msg(scroll, "documentView")
		msg(logText, "setEditable:", false)
		msg(logText, "setSelectable:", true)
		msg(logText, "setFont:", msg(cls("NSFont"), "monospacedSystemFontOfSize:weight:", float64(12), float64(0)))
	}
	msg(logWindow, "setTitle:", str(name+" · Diagnostic snapshot"))
	msg(logText, "setString:", str(report))
	msg(logText, "scrollToBeginningOfDocument:", ID(0))
	msg(logWindow, "makeKeyAndOrderFront:", ID(0))
}
