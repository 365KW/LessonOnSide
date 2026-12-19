package api

import (
	"encoding/json"
	"strings"
)

func rawJSONMissing(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed == "" || trimmed == "null"
}

func rawJSONString(raw json.RawMessage) (string, bool) {
	if rawJSONMissing(raw) {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	return value, true
}

func rawJSONFloat(raw json.RawMessage) (float64, bool) {
	if rawJSONMissing(raw) {
		return 0, false
	}
	var value float64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, false
	}
	return value, true
}

func rawJSONBool(raw json.RawMessage) (bool, bool) {
	if rawJSONMissing(raw) {
		return false, false
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, false
	}
	return value, true
}

func rawJSONArray(raw json.RawMessage) ([]json.RawMessage, bool) {
	if rawJSONMissing(raw) {
		return nil, false
	}
	var values []json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, false
	}
	return values, true
}

func rawJSONObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	if rawJSONMissing(raw) {
		return nil, false
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, false
	}
	return value, true
}
