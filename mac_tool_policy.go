//go:build darwin || mactest

package main

// CBError connection timeout, peripheral disconnected, connection failed,
// and encryption timeout. Never retry ATT rejection, permissions or lost pairing.
func transientToolError(domain string, code int) bool {
	return domain == "CBErrorDomain" && (code == 6 || code == 7 || code == 10 || code == 15)
}

func sameToolTarget(remembered, bound, actual string) bool {
	return remembered != "" && remembered == bound && bound == actual
}
