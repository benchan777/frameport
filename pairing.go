package main

// The camera can return no data while macOS is still completing the bond.
const maxReads = 20

func deviceName() []byte { return []byte("Frameport\x00") }
func pairingReply(b []byte) []byte {
	if len(b) != 4 || u32(b) == 0 {
		return nil
	}
	return words(u32(b) | 0x20000000)
}

type pairingWait struct {
	serial  uint64
	attempt int
}

func (w *pairingWait) advance() uint64 { w.serial++; return w.serial }
func (w *pairingWait) retry() bool     { return w.attempt < maxReads }
