package main

import (
	"fmt"
	"strings"
	"testing"
)

// Model the native log formatter found in libFTLPTPIP.so, including its
// decimal offsets and split command/data/response lines.
func logPart(head string, b []byte) string {
	v := "12:34:56  \\t< " + head + " >\r\n\t\t\t\t\t       +0 +1 +2 +3 +4 +5 +6 +7 +8 +9 +A +B +C +D +E +F\r\n"
	for i := 0; i < len(b); i += 16 {
		v += fmt.Sprintf("\t\t\t\t\t%04d : % X\r\n", i, b[i:min(i+16, len(b))])
	}
	return v
}
func TestNativeText(t *testing.T) {
	s := "Network SECRET and 192.168.0.1\n" +
		logPart("Command", packet(1, 0x1016, 1, words(0xdf01))) +
		logPart("Data ( PC ==> Device )", packet(2, 0x1016, 1, []byte{20, 0})) +
		logPart("Response", packet(3, 0x2001, 1, nil)) +
		logPart("Command", packet(1, 0x9054, 2, words(currentImage))) +
		logPart("Response", packet(3, 0x2009, 2, nil)) +
		logPart("Command", packet(1, 0x9053, 3, words(0, 30000))) +
		logPart("Response", packet(3, 0x2001, 3, nil)) +
		logPart("Command", packet(1, 0x1015, 4, words(0xd621))) +
		logPart("Data ( PC <== Device )", packet(2, 0x1015, 4, words(4, 12, 22, 32, 42))) +
		logPart("Response", packet(3, 0x2001, 4, nil)) +
		logPart("Command", packet(1, 0x1008, 5, words(0x12345678))) +
		logPart("Data ( PC <== Device )", packet(2, 0x1008, 5, []byte("SECRET PRIVATEFILE.JPG"))) +
		logPart("Response", packet(3, 0x2001, 5, nil))
	out, e := summarizeText(strings.NewReader(s))
	want := "XApp · camera commands (first 150)\n001  set DF01 = 20 (2 B) → 2001\n002  9054 playback → 2009\n003  9053 (0, 30000) → 2001\n004  read D621 · 4 items → 2001\n005  1008 → 2001"
	if e != nil || out != want {
		t.Fatal(out, e)
	}
}
func TestAppEventsOnly(t *testing.T) {
	s := "\ufeff2026-12-13T02:11:21.14 [thread(42)] ControlFFIR:    Java_SDK_GetExtensionObjectInfo: Start\n" +
		"2026-12-13T02:11:21.22 [thread(42)] ControlFFIR:    Java_SDK_GetExtensionObjectInfo: End (result:0)\n" +
		"time [Worker(52)] ControlFFIR: GetHandleImageToInt: value 803\n" +
		"time [Worker(52)] ControlFFIR: SetHandleImages: index : 1, value 2246921\n" +
		"time [Worker(52)] ControlFFIR: SetHandleImages: index : 2, value 2255921\n" +
		"time [Worker(52)] ImportImageModel: readThumbnail: cached. handle[12348] PRIVATE.JPG\n" +
		"time [Worker(52)] Bluetooth: secret: SSID and KEY\n"
	out, e := summarizeText(strings.NewReader(s))
	want := "XApp · app events only (first 120 groups)\n001  Java_SDK_GetExtensionObjectInfo · start\n002  Java_SDK_GetExtensionObjectInfo · end\n003  handle count 803\n004  handle added ×2\n005  readThumbnail · cache"
	if e != nil || out != want {
		t.Fatal(out, e)
	}
	for _, s := range []string{"", "123 : 00 11", "0000 : 00 01 00 00 01 00 01 10 00 00 00 00", "Camera password: SECRET", "0000 : F5 00 00 00 02 00 00 01 00 00 00 00"} {
		if v, err := summarizeText(strings.NewReader(s)); err == nil || v != "" {
			t.Fatal("unrecognized file returned content")
		}
	}
}
