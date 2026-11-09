package jsonx

import (
	"encoding/json/v2"
	"reflect"
	"strings"
	"testing"
)

func TestNumbersKeepTheirWrittenDigitsAtAnyDepth(t *testing.T) {
	var v any
	in := `{"id":9999999999999999999,"f":1.50,"n":[1e400,{"x":12345678901234567890123}],"s":"a","z":null,"b":true}`
	if err := Unmarshal([]byte(in), &v); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"id": Number("9999999999999999999"), "f": Number("1.50"),
		"n": []any{Number("1e400"), map[string]any{"x": Number("12345678901234567890123")}},
		"s": "a", "z": nil, "b": true,
	}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("got %#v, want %#v", v, want)
	}
}

func TestNumbersInAStructFieldOfTypeAnyKeepTheirDigits(t *testing.T) {
	var doc struct {
		Data []map[string]any `json:"data"`
	}
	if err := UnmarshalRead(strings.NewReader(`{"data":[{"id":324123446719117280}]}`), &doc); err != nil {
		t.Fatal(err)
	}
	if got := doc.Data[0]["id"]; got != Number("324123446719117280") {
		t.Errorf("id = %#v", got)
	}
}

func TestANumberMarshalsBareAndRoundTrips(t *testing.T) {
	b, err := json.Marshal(map[string]any{"id": Number("324123446719117280")})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"id":324123446719117280}` {
		t.Errorf("got %s", b)
	}
}

func TestDuplicateNamesAndBadUTF8AreRejected(t *testing.T) {
	var v any
	for _, in := range []string{`{"a":1,"a":2}`, "\"\xff\"", `{"a":[1,{"b":1,"b":2}]}`} {
		if err := Unmarshal([]byte(in), &v); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}
