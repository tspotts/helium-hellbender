// Package repolint holds the checks that used to be prose rules in
// CODING_STANDARDS.md. They read the repository itself, so a rule an agent or
// a person breaks fails `just check` instead of waiting for a review.
package repolint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// root is the repository root, two levels above this package.
const root = "../.."

// sourceTypes are the Source type names. config.SourceTypes lists the same
// four; they are repeated here so this package imports nothing it checks.
var sourceTypes = map[string]bool{"inventory": true, "chef": true, "relbase": true, "gcp": true}

// typeSwitchAllowed are the files where a switch on a Source's type is
// sanctioned: config.go validates each type's keys. Adding a Source type
// touches a registry (adapters, typedKeys, SourceTypes, tileOrder, the colour
// table), never a second switch.
var typeSwitchAllowed = map[string]bool{"internal/config/config.go": true}

func TestNoSecondSwitchOnSourceType(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if typeSwitchAllowed[filepath.ToSlash(rel)] {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok || sw.Tag == nil {
				return true
			}
			for _, c := range sw.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					lit, ok := e.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					if s, _ := strconv.Unquote(lit.Value); sourceTypes[s] {
						t.Errorf("%s: switch on a Source type: add a registry entry instead (CODING_STANDARDS.md, Structure)", fset.Position(sw.Pos()))
						return true
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

var adrLink = regexp.MustCompile(`\]\((\d{4}-[a-z0-9-]+\.md)\)`)

func adrFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "docs/adr/*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no ADRs found: %v", err)
	}
	return files
}

func TestADRsStartWithStatus(t *testing.T) {
	for _, f := range adrFiles(t) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(b), "\n")
		if len(lines) < 3 || !strings.HasPrefix(lines[0], "# ") || !strings.HasPrefix(lines[2], "Status: ") {
			t.Errorf("%s: want a title on line 1 and a `Status:` line on line 3", filepath.Base(f))
		}
	}
}

func TestADRsLinkBothWays(t *testing.T) {
	text := map[string]string{}
	for _, f := range adrFiles(t) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text[filepath.Base(f)] = string(b)
	}
	for name, body := range text {
		lines := strings.Split(body, "\n")
		if len(lines) < 3 {
			continue
		}
		for _, m := range adrLink.FindAllStringSubmatch(lines[2], -1) {
			other := m[1]
			if _, ok := text[other]; !ok {
				t.Errorf("%s: Status links to %s, which does not exist", name, other)
				continue
			}
			if !strings.Contains(text[other], name) {
				t.Errorf("%s: Status links to %s, but %s does not link back", name, other, other)
			}
		}
	}
}

// readOnlyScripts need no opt-in variable: they change nothing and use no
// credentials. Any other shell script under scripts/ must refuse to run
// without HH_LIVE=1, HH_DEMOS=1 or HH_EVAL=1 (e2e/smoke_live_test.go and
// e2e/demo_runner_test.go run the two main ones without it).
var readOnlyScripts = map[string]bool{
	"scripts/check-no-internal-names.sh": true,
	"scripts/release-notes.sh":           true,
	"scripts/demo/fleet.sh":              true, // sourced by run.sh, which guards
}

var optInGuard = regexp.MustCompile(`"\$\{HH_(LIVE|DEMOS|EVAL):-\}" != "1"`)

func TestScriptsRefuseWithoutOptIn(t *testing.T) {
	err := filepath.WalkDir(filepath.Join(root, "scripts"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".sh") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if readOnlyScripts[rel] {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !optInGuard.Match(b) {
			t.Errorf("%s: no HH_LIVE/HH_DEMOS/HH_EVAL opt-in guard; add one or list it in readOnlyScripts", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
