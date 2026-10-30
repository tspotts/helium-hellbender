package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryTemplateFunctionIsDocumented(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "templates.md"))
	if err != nil {
		t.Fatal(err)
	}
	for name := range funcs("") {
		if !strings.Contains(string(b), "\n### `"+name+"`\n") {
			t.Errorf("docs/templates.md has no \"### `%s`\" section", name)
		}
	}
}
