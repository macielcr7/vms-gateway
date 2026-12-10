package requestbody

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
)

type testItem struct {
	ID      int64   `json:"camera_id"`
	Seconds int64   `json:"seconds"`
	Name    *string `json:"name"`
}

type testRequest struct {
	Items []testItem `json:"recordings"`
}

func parsedBody(t *testing.T, raw string) *Buffer {
	t.Helper()
	b := New([]byte(raw))
	r := b.Reader()
	d := json.NewDecoder(r)
	d.UseNumber()
	var value any
	if err := d.Decode(&value); err != nil {
		t.Fatal(err)
	}
	b.SetValidatedJSON(value, b.CompleteJSON(d.InputOffset()), r.Size()-int64(r.Len()))
	return b
}

func TestDecodeValidatedMatchesStandardDecoder(t *testing.T) {
	tests := []struct {
		name, body string
		fast       bool
	}{
		{"ordinary", `{"recordings":[{"camera_id":9007199254740993,"seconds":60,"name":"front"},{"camera_id":2,"seconds":10}]}`, true},
		{"null fields", `{"recordings":[{"camera_id":null,"seconds":1,"name":null}]}`, true},
		{"empty array", `{"recordings":[]}`, true},
		{"null array", `{"recordings":null}`, true},
		{"unknown field", `{"recordings":[{"camera_id":1,"seconds":2,"ignored":1}]}`, false},
		{"case insensitive field", `{"recordings":[{"CAMERA_ID":1,"seconds":2}]}`, false},
		{"escaped name", `{"recordings":[{"camera_\u0069d":1,"seconds":2}]}`, false},
		{"escaped string", `{"recordings":[{"camera_id":1,"seconds":2,"name":"a\nb"}]}`, false},
		{"duplicate same case", `{"recordings":[{"camera_id":1,"camera_id":2,"seconds":2}]}`, false},
		{"duplicate with earlier type error", `{"recordings":[{"camera_id":"bad","camera_id":2,"seconds":2}]}`, false},
		{"duplicate with null", `{"recordings":[{"camera_id":1,"camera_id":null,"seconds":2}]}`, false},
		{"duplicate array", `{"recordings":[],"recordings":[{"camera_id":2,"seconds":2}]}`, false},
		{"case collisions", `{"recordings":[{"camera_id":1,"CAMERA_ID":2,"seconds":2}]}`, false},
		{"fractional integer", `{"recordings":[{"camera_id":1.0,"seconds":2}]}`, false},
		{"overflow", `{"recordings":[{"camera_id":9223372036854775808,"seconds":2}]}`, false},
		{"trailing token", `{"recordings":[]} {}`, false},
		{"trailing invalid", `{"recordings":[]} !`, false},
		{"large trailing whitespace", `{"recordings":[]}` + strings.Repeat(" ", 8000), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := parsedBody(t, tt.body)
			var got testRequest
			fast := DecodeValidated(b, &got)
			if fast != tt.fast {
				t.Fatalf("fast=%v want %v", fast, tt.fast)
			}
			var gotErr error
			if !fast {
				gotErr = json.NewDecoder(b).Decode(&got)
			}
			remaining, _ := io.ReadAll(b)
			reference := strings.NewReader(tt.body)
			var want testRequest
			wantErr := json.NewDecoder(reference).Decode(&want)
			wantRemaining, _ := io.ReadAll(reference)
			if (gotErr != nil) != (wantErr != nil) || !reflect.DeepEqual(got, want) || !bytes.Equal(remaining, wantRemaining) {
				t.Fatalf("got %+v err=%v remaining=%q; want %+v err=%v remaining=%q", got, gotErr, remaining, want, wantErr, wantRemaining)
			}
		})
	}
}

type customValue string

func (v *customValue) UnmarshalJSON([]byte) error { *v = "custom"; return nil }

func TestDecodeValidatedFallsBackForSpecialDestinations(t *testing.T) {
	tests := []struct {
		body string
		out  any
	}{
		{`{"number":"not-a-number"}`, &struct {
			Number json.Number `json:"number"`
		}{}},
		{`{"value":"x"}`, &struct {
			Value customValue `json:"value"`
		}{}},
		{`{"value":"1"}`, &struct {
			Value int `json:"value,string"`
		}{}},
		{`{"value":"x"}`, &struct {
			Value any `json:"value"`
		}{}},
		{`{"value":"new"}`, &struct {
			Value string `json:"value"`
		}{Value: "existing"}},
	}
	for _, tt := range tests {
		if DecodeValidated(parsedBody(t, tt.body), tt.out) {
			t.Fatalf("unexpected fast decode for %T", tt.out)
		}
	}
}

func legacyHash(body []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) == nil && decoder.Decode(new(any)) == io.EOF {
		if canonical, err := json.Marshal(value); err == nil {
			body = canonical
		}
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func TestHashMatchesLegacyForValidatedAndUnvalidatedBodies(t *testing.T) {
	for _, raw := range []string{
		`{"id":9007199254740993,"values":[1,1.0,1e3,null]}`,
		`{"id":1,"id":2}`, `{"id":2,"ID":1}`, `null`, `"a\\b"`,
		`{"a":1} {"b":2}`, `{"a":1} !`, `{`, "", "  ",
	} {
		t.Run(raw, func(t *testing.T) {
			want := legacyHash([]byte(raw))
			if got := CanonicalHash([]byte(raw)); got != want {
				t.Fatalf("canonical hash=%s want=%s", got, want)
			}
			plain := New([]byte(raw))
			if got, ok := plain.Hash(); !ok || got != want {
				t.Fatalf("unvalidated hash=%s ok=%v want=%s", got, ok, want)
			}
			var value any
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.UseNumber()
			if decoder.Decode(&value) == nil {
				validated := parsedBody(t, raw)
				if got, ok := validated.Hash(); !ok || got != want {
					t.Fatalf("validated hash=%s ok=%v want=%s", got, ok, want)
				}
			}
			if len(raw) > 0 {
				_, _ = plain.Read(make([]byte, 1))
				if _, ok := plain.Hash(); ok {
					t.Fatal("partly consumed body must not reuse hash")
				}
			}
		})
	}
}

func FuzzDecodeValidated(f *testing.F) {
	for _, seed := range []string{
		`{"recordings":[{"camera_id":9007199254740993,"seconds":60,"name":"front"}]}`,
		`{"recordings":[{"camera_id":1,"camera_id":null,"seconds":2}]}`,
		`{"recordings":[{"CAMERA_ID":1,"seconds":2}]}`,
		`{"recordings":null}`, `{"recordings":[]}`, `{"recordings":[]} {}`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if len(raw) > 65536 {
			t.Skip()
		}
		b := New([]byte(raw))
		reader := b.Reader()
		decoder := json.NewDecoder(reader)
		decoder.UseNumber()
		var value any
		if decoder.Decode(&value) != nil {
			t.Skip()
		}
		b.SetValidatedJSON(value, b.CompleteJSON(decoder.InputOffset()), reader.Size()-int64(reader.Len()))
		var got testRequest
		if !DecodeValidated(b, &got) {
			t.Skip()
		}
		remaining, _ := io.ReadAll(b)
		reference := strings.NewReader(raw)
		var want testRequest
		err := json.NewDecoder(reference).Decode(&want)
		wantRemaining, _ := io.ReadAll(reference)
		if err != nil || !reflect.DeepEqual(got, want) || !bytes.Equal(remaining, wantRemaining) {
			t.Fatalf("fast=%+v remaining=%q; standard=%+v error=%v remaining=%q", got, remaining, want, err, wantRemaining)
		}
	})
}
