package config

import "testing"

func TestLiteralLabel(t *testing.T) {
	for _, tc := range []struct {
		line, want string
		ok         bool
	}{
		{"name=x", "name", true},
		{" Source = x", "Source", true},
		{"{{ range .roles }}name={{ . }}", "name", true},
		{"{{ if .a }}{{ range .b }}name={{ . }}", "name", true},
		{"{{ $k }}={{ $v }}", "", false},
		{"a{{ .x }}b=1", "", false},
		{"{{ .x }}=1", "", false},
		{"no equals", "", false},
		{"{{ end }}", "", false},
		{"=v", "", false},
	} {
		got, ok := literalLabel(tc.line)
		if got != tc.want || ok != tc.ok {
			t.Errorf("literalLabel(%q) = %q, %v; want %q, %v", tc.line, got, ok, tc.want, tc.ok)
		}
	}
}
