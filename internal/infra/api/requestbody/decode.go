package requestbody

import (
	"bytes"
	"encoding"
	"encoding/json"
	"io"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

var (
	jsonUnmarshaler = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()
	textUnmarshaler = reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()
	jsonNumber      = reflect.TypeOf(json.Number(""))
	structFields    sync.Map // reflect.Type -> map of exact JSON names to field indices
)

type fieldSet struct {
	fields map[string]int
	usable bool
}

// DecodeValidated reuses a validated JSON tree only for a conservative subset
// of encoding/json's DTO rules. Duplicate keys, case-folded names, escaped
// strings, unknown fields, custom unmarshalers and nonzero destinations all
// fall back to encoding/json. On failure the destination is not modified.
func DecodeValidated(body io.Reader, out any) bool {
	b, ok := body.(*Buffer)
	if !ok || !b.Unread() || !b.validated || !b.complete {
		return false
	}
	dst := reflect.ValueOf(out)
	if dst.Kind() != reflect.Pointer || dst.IsNil() || dst.Elem().Kind() != reflect.Struct || !dst.Elem().IsZero() {
		return false
	}
	if !supportedImmediateType(dst.Elem().Type()) || !fieldsFor(dst.Elem().Type()).usable {
		return false
	}
	counts, ok := jsonKeyCounts(b.data)
	if !ok {
		return false
	}
	tmp := reflect.New(dst.Elem().Type()).Elem()
	if !assignJSON(tmp, b.value, counts) {
		return false
	}
	for _, n := range counts {
		if *n != 0 {
			return false
		}
	}
	dst.Elem().Set(tmp)
	// Match the amount encoding/json read while decoding this value. A decoder
	// may buffer trailing whitespace without reading the entire source.
	_, _ = b.reader.Seek(b.decodedBytes, io.SeekStart)
	return true
}

// Counting the names occurring as JSON keys and comparing them to the decoded
// tree detects duplicates at every level. Escapes are deliberately excluded:
// they can change a key's spelling and are handled by the standard decoder.
func jsonKeyCounts(data []byte) (map[string]*int, bool) {
	if bytes.IndexByte(data, '\\') >= 0 {
		return nil, false
	}
	counts := make(map[string]*int)
	for i := 0; i < len(data); i++ {
		if data[i] != '"' {
			continue
		}
		end := bytes.IndexByte(data[i+1:], '"')
		if end < 0 {
			return nil, false
		}
		end += i + 1
		j := end + 1
		for j < len(data) && (data[j] == ' ' || data[j] == '\t' || data[j] == '\r' || data[j] == '\n') {
			j++
		}
		if j < len(data) && data[j] == ':' {
			key := data[i+1 : end]
			if count, ok := counts[string(key)]; ok {
				*count++
			} else {
				count := 1
				counts[string(key)] = &count
			}
		}
		i = end
	}
	return counts, true
}

func assignJSON(dst reflect.Value, value any, counts map[string]*int) bool {
	t := dst.Type()
	if !supportedImmediateType(t) {
		return false
	}
	if value == nil {
		return true
	}
	if dst.Kind() == reflect.Pointer {
		dst.Set(reflect.New(t.Elem()))
		return assignJSON(dst.Elem(), value, counts)
	}
	switch dst.Kind() {
	case reflect.Struct:
		obj, ok := value.(map[string]any)
		if !ok {
			return false
		}
		fields := fieldsFor(t)
		if !fields.usable {
			return false
		}
		for name, child := range obj {
			idx, found := fields.fields[name]
			count := counts[name]
			if !found || count == nil || *count <= 0 {
				return false
			}
			*count--
			if !assignJSON(dst.Field(idx), child, counts) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return false
		}
		array, ok := value.([]any)
		if !ok {
			return false
		}
		dst.Set(reflect.MakeSlice(t, len(array), len(array)))
		for i, v := range array {
			if !assignJSON(dst.Index(i), v, counts) {
				return false
			}
		}
		return true
	case reflect.String:
		v, ok := value.(string)
		if !ok {
			return false
		}
		dst.SetString(v)
		return true
	case reflect.Bool:
		v, ok := value.(bool)
		if !ok {
			return false
		}
		dst.SetBool(v)
		return true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v, ok := value.(json.Number)
		if !ok {
			return false
		}
		i, err := strconv.ParseInt(string(v), 10, t.Bits())
		if err != nil {
			return false
		}
		dst.SetInt(i)
		return true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		v, ok := value.(json.Number)
		if !ok {
			return false
		}
		u, err := strconv.ParseUint(string(v), 10, t.Bits())
		if err != nil {
			return false
		}
		dst.SetUint(u)
		return true
	case reflect.Float32, reflect.Float64:
		v, ok := value.(json.Number)
		if !ok {
			return false
		}
		f, err := strconv.ParseFloat(string(v), t.Bits())
		if err != nil {
			return false
		}
		dst.SetFloat(f)
		return true
	default:
		return false
	}
}

// Reject plainly unsupported fields before scanning the body. Struct fields are
// checked lazily to avoid walking recursive Go types in this preflight.
func supportedImmediateType(t reflect.Type) bool {
	for {
		if t == jsonNumber || t.Implements(jsonUnmarshaler) || t.Implements(textUnmarshaler) ||
			(t.Kind() != reflect.Pointer && (reflect.PointerTo(t).Implements(jsonUnmarshaler) || reflect.PointerTo(t).Implements(textUnmarshaler))) {
			return false
		}
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice:
			if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 {
				return false
			}
			t = t.Elem()
		case reflect.Struct, reflect.String, reflect.Bool,
			reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
			reflect.Float32, reflect.Float64:
			return true
		default:
			return false
		}
	}
}

func fieldsFor(t reflect.Type) fieldSet {
	if v, ok := structFields.Load(t); ok {
		return v.(fieldSet)
	}
	result := fieldSet{fields: make(map[string]int), usable: true}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous {
			result.usable = false
			break
		}
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("json")
		name, options, _ := strings.Cut(tag, ",")
		if name == "-" {
			continue
		}
		if !supportedImmediateType(f.Type) {
			result.usable = false
		}
		if name == "" {
			name = f.Name
		}
		for _, opt := range strings.Split(options, ",") {
			if opt == "string" {
				result.usable = false
			}
		}
		// Restrict names to an unambiguous subset of encoding/json's tag grammar.
		for _, c := range name {
			if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_') {
				result.usable = false
			}
		}
		if _, duplicate := result.fields[name]; duplicate {
			result.usable = false
		}
		result.fields[name] = i
	}
	actual, _ := structFields.LoadOrStore(t, result)
	return actual.(fieldSet)
}
