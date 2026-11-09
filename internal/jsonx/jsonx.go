// Package jsonx decodes the responses Templates read: JSON into any, with
// every number kept as the digits it was written with. encoding/json/v2 has
// no UseNumber, and decoding a number into any gives a float64, which turns
// a 19-digit id into 1e+19.
package jsonx

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
)

// Number is a JSON number as written, like v1's json.Number. It marshals back
// as a bare number.
type Number string

func (n Number) String() string { return string(n) }

// MarshalJSON writes the digits as written.
func (n Number) MarshalJSON() ([]byte, error) {
	if !jsontext.Value(n).IsValid() || jsontext.Value(n).Kind() != '0' {
		return nil, errors.New("jsonx: invalid number " + string(n))
	}
	return []byte(n), nil
}

// marshalOpts make Marshal write the bytes encoding/json v1 wrote. Those
// bytes are stored, hashed into fingerprints and sorted on, so a change in them
// would mark every cached Scope stale or reorder Hosts. v2's defaults differ in
// map key order, nil slices and maps, and HTML escaping.
var marshalOpts = json.JoinOptions(
	json.Deterministic(true),
	json.FormatNilSliceAsNull(true),
	json.FormatNilMapAsNull(true),
	jsontext.EscapeForHTML(true),
	jsontext.EscapeForJS(true),
)

// Marshal is json.Marshal with v1's bytes: map keys sorted, nil slices and maps
// as null, and <, > and & escaped. extra options are applied after those.
func Marshal(v any, extra ...json.Options) ([]byte, error) {
	return json.Marshal(v, json.JoinOptions(append([]json.Options{marshalOpts}, extra...)...))
}

var opts json.Options

func init() {
	opts = json.WithUnmarshalers(json.UnmarshalFromFunc(decodeAny))
}

// Unmarshal parses b into v. An any, anywhere in v, holds a Number for a JSON
// number, a map[string]any for an object and a []any for an array. Like v2's
// own, it rejects duplicate object names and invalid UTF-8.
func Unmarshal(b []byte, v any) error { return json.Unmarshal(b, v, opts) }

// UnmarshalRead is Unmarshal from a reader.
func UnmarshalRead(r io.Reader, v any) error { return json.UnmarshalRead(r, v, opts) }

func decodeAny(dec *jsontext.Decoder, v *any) error {
	switch dec.PeekKind() {
	case '0':
		val, err := dec.ReadValue()
		if err != nil {
			return err
		}
		*v = Number(val)
	case '{':
		m := map[string]any{}
		if err := json.UnmarshalDecode(dec, &m, opts); err != nil {
			return err
		}
		*v = m
	case '[':
		s := []any{}
		if err := json.UnmarshalDecode(dec, &s, opts); err != nil {
			return err
		}
		*v = s
	case '"':
		var s string
		if err := json.UnmarshalDecode(dec, &s); err != nil {
			return err
		}
		*v = s
	case 't', 'f':
		var b bool
		if err := json.UnmarshalDecode(dec, &b); err != nil {
			return err
		}
		*v = b
	default: // null; an invalid token is the decoder's to report
		if _, err := dec.ReadValue(); err != nil {
			return err
		}
		*v = nil
	}
	return nil
}
