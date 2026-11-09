package sample

import (
	"os"
	"strings"
	"testing"
	"time"
)

// A Sample that is loaded and saved again must not round the numbers in it,
// nor quote them.
func TestSampleKeepsNumbersAsWrittenAcrossLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	in := `{"source":"chef","type":"chef","saved_at":"2026-11-08T00:00:00Z","hosts":[{"id":324123446719117280,"huge":12345678901234567890123,"f":1.50,"s":"1"}]}`
	if err := os.WriteFile(Path(dir, "chef"), []byte(in), 0o600); err != nil {
		t.Fatal(err)
	}

	doc, err := Load(dir, "chef")
	if err != nil {
		t.Fatal(err)
	}
	host := doc.Hosts[0].(map[string]any)
	for k, want := range map[string]string{"id": "324123446719117280", "huge": "12345678901234567890123", "f": "1.50", "s": "1"} {
		if got := scalar(host[k]); got != want {
			t.Errorf("scalar(%s) = %q, want %q", k, got, want)
		}
	}

	path, err := Save(dir, doc)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, want := range []string{`"id": 324123446719117280`, `"huge": 12345678901234567890123`, `"f": 1.50`, `"s": "1"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("saved Sample lacks %s:\n%s", want, b)
		}
	}
}

func TestSampleWithNoHostsSavesNullNotAnEmptyList(t *testing.T) {
	dir := t.TempDir()
	path, err := Save(dir, Doc{Source: "chef", Type: "chef", SavedAt: time.Unix(0, 0).UTC()})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"hosts": null`) {
		t.Errorf("saved Sample = %s", b)
	}
}
