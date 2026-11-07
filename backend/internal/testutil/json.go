package testutil

import (
	"encoding/json"
	"reflect"
	"testing"
)

// AssertJSON compares public/cache contracts without depending on object key order.
func AssertJSON(t *testing.T, got, want any) {
	t.Helper()
	decode := func(value any) any {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var decoded any
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	if actual, expected := decode(got), decode(want); !reflect.DeepEqual(actual, expected) {
		t.Fatalf("JSON contract changed\ngot:  %#v\nwant: %#v", actual, expected)
	}
}
