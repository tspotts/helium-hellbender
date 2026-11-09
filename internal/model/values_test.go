package model

import (
	"encoding/json/v2"
	"reflect"
	"testing"
)

func TestValuesAreAStringForOneValueAndAnArrayForSeveral(t *testing.T) {
	for _, c := range []struct {
		v    Values
		json string
	}{
		{Values{"a"}, `"a"`},
		{Values{"a", "b"}, `["a","b"]`},
		{Values{}, `[]`},
		{nil, `[]`},
	} {
		b, err := json.Marshal(c.v)
		if err != nil || string(b) != c.json {
			t.Errorf("Marshal(%#v) = %s, %v, want %s", c.v, b, err, c.json)
		}
	}
}

func TestValuesReadAStringAnArrayOrNull(t *testing.T) {
	for _, c := range []struct {
		json string
		want Values
	}{
		{`"a"`, Values{"a"}},
		{`["a"]`, Values{"a"}},
		{`["a","b"]`, Values{"a", "b"}},
		{`[]`, Values{}},
		{`null`, nil},
	} {
		var got Values
		if err := json.Unmarshal([]byte(c.json), &got); err != nil {
			t.Errorf("Unmarshal(%s): %v", c.json, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Unmarshal(%s) = %#v, want %#v", c.json, got, c.want)
		}
	}
	var bad Values
	if err := json.Unmarshal([]byte(`5`), &bad); err == nil {
		t.Error("Unmarshal(5) succeeded, want an error")
	}
}
