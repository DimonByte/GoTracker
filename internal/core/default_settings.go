package core

import (
	_ "embed"
	"encoding/json"
	"log"
)

// default_settings.json holds what new accounts start with. It is built into
// the program, so changing it (and rebuilding) changes the defaults.
//
//go:embed default_settings.json
var defaultSettingsJSON []byte

// DefaultUserSettings returns the settings a new account starts with.
func DefaultUserSettings() UserSettings {
	var st UserSettings
	if err := json.Unmarshal(defaultSettingsJSON, &st); err != nil {
		log.Printf("default_settings.json: %v", err)
		st = UserSettings{}
	}
	st.Normalize()
	return st
}
