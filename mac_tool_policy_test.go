//go:build darwin || mactest

package main

import "testing"

func TestMacToolRegistrationPolicy(t *testing.T) {
	for _, code := range []int{6, 7, 10, 15} {
		if !transientToolError("CBErrorDomain", code) || transientToolError("CBATTErrorDomain", code) {
			t.Fatal(code)
		}
	}
	for _, code := range []int{0, 3, 5, 12, 14} {
		if transientToolError("CBErrorDomain", code) {
			t.Fatal(code)
		}
	}
	if !sameToolTarget("camera", "camera", "camera") {
		t.Fatal("matching target refused")
	}
	for _, v := range [][3]string{{"", "", ""}, {"", "camera", "camera"}, {"camera", "other", "camera"}, {"camera", "camera", "other"}} {
		if sameToolTarget(v[0], v[1], v[2]) {
			t.Fatal("unsafe retry", v)
		}
	}
}
