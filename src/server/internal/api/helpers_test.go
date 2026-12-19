package api_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type jsonObj struct {
	t      *testing.T
	fields map[string]json.RawMessage
}

func newJSONObj(t *testing.T, fields map[string]json.RawMessage) jsonObj {
	t.Helper()
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	return jsonObj{t: t, fields: fields}
}

func (o jsonObj) fail(format string, args ...interface{}) {
	o.t.Helper()
	o.t.Fatalf(format, args...)
}

func (o jsonObj) has(key string) bool {
	_, ok := o.fields[key]
	return ok
}

func (o jsonObj) fieldCount() int {
	return len(o.fields)
}

func (o jsonObj) isNull(key string) bool {
	raw, ok := o.fields[key]
	if !ok {
		return true
	}
	return strings.TrimSpace(string(raw)) == "null"
}

func (o jsonObj) value(key string) json.RawMessage {
	raw, ok := o.fields[key]
	if !ok {
		o.fail("missing key %q", key)
	}
	return raw
}

func (o jsonObj) str(key string) string {
	o.t.Helper()
	var value string
	if err := json.Unmarshal(o.value(key), &value); err != nil {
		o.fail("key %q is not a string: %v", key, err)
	}
	return value
}

func (o jsonObj) num(key string) float64 {
	o.t.Helper()
	var value float64
	if err := json.Unmarshal(o.value(key), &value); err != nil {
		o.fail("key %q is not a number: %v", key, err)
	}
	return value
}

func (o jsonObj) integer(key string) int64 {
	o.t.Helper()
	return int64(o.num(key))
}

func (o jsonObj) boolean(key string) bool {
	o.t.Helper()
	var value bool
	if err := json.Unmarshal(o.value(key), &value); err != nil {
		o.fail("key %q is not a boolean: %v", key, err)
	}
	return value
}

func (o jsonObj) obj(key string) jsonObj {
	o.t.Helper()
	raw := o.value(key)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		o.fail("key %q is not an object: %v", key, err)
	}
	return newJSONObj(o.t, fields)
}

func (o jsonObj) objOrNil(key string) *jsonObj {
	o.t.Helper()
	if o.isNull(key) {
		return nil
	}
	value := o.obj(key)
	return &value
}

func (o jsonObj) array(key string) []json.RawMessage {
	o.t.Helper()
	var items []json.RawMessage
	if err := json.Unmarshal(o.value(key), &items); err != nil {
		o.fail("key %q is not an array: %v", key, err)
	}
	return items
}

func (o jsonObj) arrayLen(key string) int {
	o.t.Helper()
	return len(o.array(key))
}

func (o jsonObj) objects(key string) []jsonObj {
	o.t.Helper()
	rawItems := o.array(key)
	items := make([]jsonObj, len(rawItems))
	for index, raw := range rawItems {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			o.fail("key %q item %d is not an object: %v", key, index, err)
		}
		items[index] = newJSONObj(o.t, fields)
	}
	return items
}

func (o jsonObj) numbers(key string) []float64 {
	o.t.Helper()
	var values []float64
	if err := json.Unmarshal(o.value(key), &values); err != nil {
		o.fail("key %q is not a number array: %v", key, err)
	}
	return values
}

// request builds a JSON object payload from alternating key/value arguments.
// Values are marshaled with encoding/json before being stored as raw JSON.
func request(pairs ...interface{}) map[string]json.RawMessage {
	if len(pairs)%2 != 0 {
		panic("request requires alternating key/value arguments")
	}
	out := make(map[string]json.RawMessage, len(pairs)/2)
	for index := 0; index < len(pairs); index += 2 {
		key, ok := pairs[index].(string)
		if !ok {
			panic(fmt.Sprintf("request key at index %d is not a string", index))
		}
		raw, err := json.Marshal(pairs[index+1])
		if err != nil {
			panic(fmt.Sprintf("marshal request field %q: %v", key, err))
		}
		out[key] = raw
	}
	return out
}

func rawValue(t *testing.T, value interface{}) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal raw value: %v", err)
	}
	return raw
}
