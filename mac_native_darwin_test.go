package main

import "encoding/json"

// Verify preference serialization at the native boundary instead of testing HTML on Mac.
func webPreferenceMatches(id string, v bool) bool {
	var response struct{ Options map[string]bool }
	if json.Unmarshal([]byte(nativeRequest(`{"Action":"preferences"}`)), &response) != nil {
		return false
	}
	name := map[string]string{"autoGallery": "Gallery", "restore": "Restore", "diagnosticLogging": "Diagnostics"}[id]
	if id == "single" {
		_, present := response.Options["Single"]
		return !present
	}
	value, present := response.Options[name]
	return present && value == v
}
