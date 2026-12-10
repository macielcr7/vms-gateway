package middleware

import (
	"bytes"
	"testing"
)

func TestJSONEncode(t *testing.T) {
	var b bytes.Buffer
	if err := jsonEncode(&b, map[string]any{"a": "b"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.Len() == 0 {
		t.Fatalf("expected output")
	}
}
