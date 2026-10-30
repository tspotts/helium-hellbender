package engine

import (
	"strings"
	"testing"
)

// Each case is a tile that writes one row, r; want is its values joined by
// commas, and empty when the row is left out. A function that takes a missing
// value gives empty, never an error (story 22).
func TestTemplateFunctions(t *testing.T) {
	for _, tc := range []struct{ name, tile, data, want string }{
		{"upper", `r={{ .s | upper }}`, `{"s":"Web1"}`, "WEB1"},
		{"upper of absent", `r={{ .s | upper }}`, `{}`, ""},

		{"reverse", `{{ range .l | reverse }}r={{ . }}
{{ end }}`, `{"l":["a","b","c"]}`, "c,b,a"},
		{"reverse of a sort", `{{ range .l | sort | reverse }}r={{ . }}
{{ end }}`, `{"l":["b","A","c"]}`, "c,b,A"},
		{"reverse of absent", `{{ range .l | reverse }}r={{ . }}
{{ end }}`, `{}`, ""},

		{"int compares", `r={{ lt (int .port) 1024 }}`, `{"port":22}`, "true"},
		{"int compares a large port", `r={{ lt (int .port) 1024 }}`, `{"port":22022}`, "false"},
		{"int reads a string", `r={{ int .port }}`, `{"port":"42"}`, "42"},
		{"int drops a fraction", `r={{ int .n }}`, `{"n":1.9}`, "1"},
		{"int of text is 0", `r={{ int .n }}`, `{"n":"abc"}`, "0"},
		{"int of absent is 0", `r={{ int .n }}`, `{}`, "0"},

		{"split", `{{ range split "." .n }}r={{ . }}
{{ end }}`, `{"n":"a.b.c"}`, "a,b,c"},
		{"split then index", `r={{ index (split "." .n) 0 }}`, `{"n":"a.b.c"}`, "a"},
		{"split of absent", `{{ range split "." .n }}r={{ . }}
{{ end }}`, `{}`, ""},

		{"trim_suffix", `r={{ .n | trim_suffix ".internal" }}`, `{"n":"web1.internal"}`, "web1"},
		{"trim_suffix that does not match", `r={{ .n | trim_suffix ".internal" }}`, `{"n":"web1.corp"}`, "web1.corp"},
		{"trim_suffix of absent", `r={{ .n | trim_suffix ".internal" }}`, `{}`, ""},

		{"trim_prefix", `r={{ .n | trim_prefix "www." }}`, `{"n":"www.web1"}`, "web1"},
		{"trim_prefix that does not match", `r={{ .n | trim_prefix "www." }}`, `{"n":"web1"}`, "web1"},
		{"trim_prefix of absent", `r={{ .n | trim_prefix "www." }}`, `{}`, ""},

		{"replace", `r={{ .n | replace "." "-" }}`, `{"n":"a.b.c"}`, "a-b-c"},
		{"replace of absent", `r={{ .n | replace "." "-" }}`, `{}`, ""},

		{"join", `r={{ .l | join ", " }}`, `{"l":["a","b"]}`, "a, b"},
		{"join of absent", `r={{ .l | join ", " }}`, `{}`, ""},

		{"sort_num is numeric", `{{ range .l | sort_num }}r={{ . }}
{{ end }}`, `{"l":[10,9,100]}`, "9,10,100"},
		{"sort_num reads text", `{{ range .l | sort_num }}r={{ . }}
{{ end }}`, `{"l":["10","9","100"]}`, "9,10,100"},
		{"sort_num puts text after numbers", `{{ range .l | sort_num }}r={{ . }}
{{ end }}`, `{"l":["b",3,"a",1]}`, "1,3,a,b"},
		{"sort_num reversed", `{{ range .l | sort_num | reverse }}r={{ . }}
{{ end }}`, `{"l":[10,9,100]}`, "100,10,9"},
		{"sort_num of absent", `{{ range .l | sort_num }}r={{ . }}
{{ end }}`, `{}`, ""},

		{"short_name of an FQDN", `r={{ short_name .n }}`, `{"n":"Web1.Corp.Example.com"}`, "Web1"},
		{"short_name of a trailing dot", `r={{ short_name .n }}`, `{"n":"web1.corp.example.com."}`, "web1"},
		{"short_name of a short name", `r={{ short_name .n }}`, `{"n":"web1"}`, "web1"},
		{"short_name leaves an IP address", `r={{ short_name .n }}`, `{"n":"10.0.0.5"}`, "10.0.0.5"},
		{"short_name of absent", `r={{ short_name .n }}`, `{}`, ""},

		{"contains", `r={{ contains "prod" .n }}`, `{"n":"web-prod-1"}`, "true"},
		{"contains is false", `r={{ contains "prod" .n }}`, `{"n":"web-stage-1"}`, "false"},
		{"contains of absent", `r={{ contains "prod" .n }}`, `{}`, "false"},
		{"has_prefix", `r={{ has_prefix "web" .n }}`, `{"n":"web1"}`, "true"},
		{"has_prefix is false", `r={{ has_prefix "db" .n }}`, `{"n":"web1"}`, "false"},
		{"has_prefix of absent", `r={{ has_prefix "web" .n }}`, `{}`, "false"},
		{"has_suffix", `r={{ has_suffix ".internal" .n }}`, `{"n":"web1.internal"}`, "true"},
		{"has_suffix is false", `r={{ has_suffix ".internal" .n }}`, `{"n":"web1.corp"}`, "false"},
		{"has_suffix of absent", `r={{ has_suffix ".internal" .n }}`, `{}`, "false"},

		{"match", `r={{ match "^web[0-9]+[.]" .n }}`, `{"n":"web12.corp"}`, "true"},
		{"match is unanchored", `r={{ match "prod" .n }}`, `{"n":"web-prod-1"}`, "true"},
		{"match is case-sensitive", `r={{ match "prod" .n }}`, `{"n":"web-PROD-1"}`, "false"},
		{"match with (?i)", `r={{ match "(?i)prod" .n }}`, `{"n":"web-PROD-1"}`, "true"},
		{"match is false", `r={{ match "^db" .n }}`, `{"n":"web1"}`, "false"},
		{"match of absent", `r={{ match "prod" .n }}`, `{}`, "false"},

		{"values", `{{ range values .m }}r={{ . }}
{{ end }}`, `{"m":{"b":"2","a":"1"}}`, "1,2"},
		{"values of absent", `{{ range values .m }}r={{ . }}
{{ end }}`, `{}`, ""},
		{"values of a number table", `{{ range values .m | sort_num }}r={{ . }}
{{ end }}`, `{"m":{"x":10,"y":9}}`, "9,10"},

		{"len counts characters", `r={{ len .s }}`, `{"s":"héllo"}`, "5"},
		{"slice counts characters", `r={{ slice .s 1 3 }}`, `{"s":"héllo"}`, "él"},
		{"slice cannot cut a character", `r={{ slice .s 0 2 }}`, `{"s":"éa"}`, "éa"},
		{"index of text is a character", `r={{ index .s 1 }}`, `{"s":"héllo"}`, "é"},

		{"first", `r={{ first .l }}`, `{"l":["a","b"]}`, "a"},
		{"first of empty", `r={{ first .l }}`, `{"l":[]}`, ""},
		{"first of absent", `r={{ first .l }}`, `{}`, ""},
		{"last", `r={{ last .l }}`, `{"l":["a","b"]}`, "b"},
		{"last of empty", `r={{ last .l }}`, `{"l":[]}`, ""},
		{"last of absent", `r={{ last .l }}`, `{}`, ""},
		{"first of a sort", `r={{ .l | sort | first }}`, `{"l":["b","A"]}`, "A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := render(t, Spec{HostName: `h`, Tile: tc.tile}, tc.data)
			got := ""
			if len(o.Rows) > 0 {
				got = strings.Join(o.Rows[0].Values, ",")
			}
			if got != tc.want {
				t.Errorf("%s = %q, want %q", tc.tile, got, tc.want)
			}
		})
	}
}

// A pattern that does not compile is a mistake in the config, not a missing
// value, so it fails the render and `hh config check` shows it.
func TestMatchWithABadPatternFailsTheRender(t *testing.T) {
	e, err := New(Spec{HostName: `h`, Tile: `r={{ match "(" .n }}`})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Render(decode(t, `{"n":"web1"}`)); err == nil || !strings.Contains(err.Error(), "match") {
		t.Errorf("err = %v, want one that names match", err)
	}
}
