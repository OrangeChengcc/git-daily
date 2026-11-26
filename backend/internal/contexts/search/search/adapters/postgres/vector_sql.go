package postgres

import (
	"encoding/json"
)

func VectorText(v []float32) string { b, _ := json.Marshal(v); return string(b) }
