package main

import "fmt"

const transfer = "BD17BA04-B76B-4892-A545-B73BA1F74DAE"

// XApp's first and second registration lists. Notifications only. Frameport
// does not change time, location, logging, IPTC or transfer preferences.
func subscriptions(ap, ssid string) []string {
	return []string{
		ap, transfer, "F9150137-5D40-4801-A8DC-F7FC5B01DA50", "AD06C7B7-F41A-46F4-A29A-712055319122",
		"7170FD5A-56D9-4C19-B043-7A7047D8E1A0", ssid, "75823784-FBB7-4B71-ABAE-CD9A34072E3C",
		"E6692C5C-B7CD-44F4-95FC-EDA07CE32560", "AAB609C4-94DD-4D89-BC60-665D5090B828",
		"2A125640-706D-4DD1-B420-C0F4AB93C361", "82A9F452-C5CE-4EF5-8203-3FC9A47F8171",
		"DEEF7187-3F43-4364-9E22-11A8C8A15951", "C95D91AE-B247-4D6D-8661-7DD5D6A0F85B",
	}
}

type wifiState struct {
	state uint16
	valid bool
}

func (w *wifiState) parse(b []byte) {
	w.valid = len(b) == 2
	if w.valid {
		w.state = u16(b)
	}
}
func (w wifiState) ready() bool { return w.valid && w.state == 0x8001 }
func (w wifiState) label() string {
	if !w.valid {
		return "No Wi-Fi status received"
	}
	switch w.state {
	case 0x8000:
		return "Camera Wi-Fi is off (8000)"
	case 0x8001:
		return "Camera Wi-Fi is ready (8001)"
	case 0x8002:
		return "Camera Wi-Fi is starting (8002)"
	case 0x8003:
		return "Wi-Fi reserved for automatic transfer (8003)"
	}
	return fmt.Sprintf("Unrecognized Wi-Fi status (%04X)", w.state)
}
