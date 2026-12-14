package main

import "testing"

func TestSignalDuringImport(t *testing.T) {
	old := sampleSignal
	defer func() { sampleSignal = old; activeSignal.Store(nil) }()
	// Signal polling must not acquire the command lock during a photo.
	lock.Lock()
	defer lock.Unlock()
	sampleSignal = func(s *signalTarget) signalReading { return signalReading{DBM: -62} }
	activeSignal.Store(&signalTarget{version: 8})
	if currentSignal(7) != nil {
		t.Fatal("stale gallery")
	}
	val, e := action(request{Action: "wifiSignal", Version: 8})
	if e != nil || val.(*signalReading).DBM != -62 {
		t.Fatal(val, e)
	}
	for _, v := range []int{0, -127, 2, -190} {
		sampleSignal = func(s *signalTarget) signalReading { return signalReading{DBM: v} }
		if currentSignal(8) != nil {
			t.Fatal("invalid reading", v)
		}
	}
	sampleSignal = func(s *signalTarget) signalReading {
		if currentSignal(8) != nil {
			t.Fatal("overlapping reads")
		}
		activeSignal.Store(nil)
		return signalReading{DBM: -64}
	}
	if currentSignal(8) != nil || currentSignal(8) != nil {
		t.Fatal("sample after disconnect")
	}
}
