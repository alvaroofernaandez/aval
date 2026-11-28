package mcp

import (
	"encoding/json"
	"strings"
)

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}
