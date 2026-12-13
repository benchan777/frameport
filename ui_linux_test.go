package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestInterface(t *testing.T) {
	if os.Getenv("FRAMEPORT_UI_TEST") == "" {
		t.Skip()
	}
	bluetooth = func(s string) {
		if s == "compare" {
			picked <- os.Getenv("TEST_COMPARE")
		}
		if s == "choose" {
			picked <- os.Getenv("TEST_DEST")
		}
	}
	fmt.Println(serve())
	time.Sleep(120 * time.Second)
}
