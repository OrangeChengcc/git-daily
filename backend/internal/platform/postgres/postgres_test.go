package postgres

import "testing"

func TestStringArrayRoundTrip(t *testing.T) {
	original := StringArray{"go", `with"quote`, `back\slash`, "multi word", ""}
	value, err := original.Value()
	if err != nil {
		t.Fatalf("Value() error: %v", err)
	}
	var restored StringArray
	if err := restored.Scan(value); err != nil {
		t.Fatalf("Scan() error: %v", err)
	}
	if len(restored) != len(original) {
		t.Fatalf("length mismatch: got %d, want %d", len(restored), len(original))
	}
	for i := range original {
		if restored[i] != original[i] {
			t.Errorf("item %d: got %q, want %q", i, restored[i], original[i])
		}
	}
}

func TestStringArrayNilAndEmpty(t *testing.T) {
	var nilArray StringArray
	value, err := nilArray.Value()
	if err != nil || value != nil {
		t.Fatalf("nil array should produce nil SQL value, got %v, err %v", value, err)
	}
	empty := StringArray{}
	value, err = empty.Value()
	if err != nil || value != "{}" {
		t.Fatalf("empty array should produce {}, got %v, err %v", value, err)
	}
	var restored StringArray
	if err := restored.Scan("{}"); err != nil || len(restored) != 0 {
		t.Fatalf("empty array scan mismatch: %v, %v", restored, err)
	}
	if err := restored.Scan(nil); err != nil || restored != nil {
		t.Fatalf("nil scan mismatch: %v, %v", restored, err)
	}
}
