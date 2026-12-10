// Package requestbody keeps bounded request bytes available to downstream consumers.
package requestbody

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
)

// Buffer owns the bytes already read under the control-body limit. Its position
// is significant: cached data may be used only while the body is unconsumed.
type Buffer struct {
	data         []byte
	reader       *bytes.Reader
	value        any
	complete     bool
	validated    bool
	decodedBytes int64
	setLength    bool
}

func New(data []byte) *Buffer {
	return &Buffer{data: data, reader: bytes.NewReader(data)}
}

// NewBounded records whether kin-openapi would have set ContentLength while
// restoring a body that originally had no GetBody factory.
func NewBounded(data []byte, setLength bool) *Buffer {
	b := New(data)
	b.setLength = setLength
	return b
}

func (b *Buffer) ValidationContentLength() (int64, bool) {
	return int64(len(b.data)), b.setLength
}

func (b *Buffer) Read(p []byte) (int, error) { return b.reader.Read(p) }
func (b *Buffer) Close() error               { return nil }

// Reader returns an independent reader for validation, without consuming Body.
func (b *Buffer) Reader() *bytes.Reader { return bytes.NewReader(b.data) }

func (b *Buffer) Unread() bool { return b.reader.Len() == len(b.data) }

// CompleteJSON reports whether only JSON whitespace follows the first value.
func (b *Buffer) CompleteJSON(offset int64) bool {
	if offset < 0 || offset > int64(len(b.data)) {
		return false
	}
	for _, c := range b.data[offset:] {
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			return false
		}
	}
	return true
}

// SetValidatedJSON records the unmodified schema-validated value. A complete
// value has no trailing JSON value or invalid trailing token.
func (b *Buffer) SetValidatedJSON(value any, complete bool, decodedBytes int64) {
	b.value, b.complete, b.validated = value, complete, true
	b.decodedBytes = decodedBytes
}

// Hash is identical to the existing idempotency canonicalization. It never
// returns a hash after any bytes have been consumed.
func (b *Buffer) Hash() (string, bool) {
	if !b.Unread() {
		return "", false
	}
	if b.validated && b.complete {
		if canonical, err := json.Marshal(b.value); err == nil {
			return digest(canonical), true
		}
	}
	return CanonicalHash(b.data), true
}

// CanonicalHash uses the same UseNumber and trailing-token rules as the
// gateway's original idempotency implementation, including its raw fallback.
func CanonicalHash(body []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var v any
	if err := decoder.Decode(&v); err == nil && decoder.Decode(new(any)) == io.EOF {
		if canonical, err := json.Marshal(v); err == nil {
			body = canonical
		}
	}
	return digest(body)
}

func digest(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}
