package mcp

import (
	"bytes"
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

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }
