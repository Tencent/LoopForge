package domain

import "encoding/json"

// JiraBodyHash preserves the existing import fingerprint across upgrades.
func JiraBodyHash(title, description string) string {
	return TrackerBodyHash(title, description)
}

func TrackerBodyHash(title, description string) string {
	data, _ := json.Marshal([2]string{title, description})
	return ContentHash(string(data))
}
