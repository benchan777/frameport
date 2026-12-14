//go:build darwin || mactest

package main

import "strings"

func init() {
	appVersion = "0.39.8"
	page = strings.Replace(page, "0.39</small>", appVersion+"</small>", 1)
}
