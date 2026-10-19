package picker

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// View renders the picker for a terminal of the given size, using "\n" line
// breaks: the query prompt, one line per Host, a preview pane for the
// highlighted Host, and the footer.
func (m Model) View(width, height int) string {
	if width < 20 {
		width = 20
	}
	if height < 8 {
		height = 8
	}
	var b strings.Builder
	line := func(s string) { b.WriteString(clip(s, width) + "\n") }

	line("> " + m.Query)
	line(fmt.Sprintf("  %d/%d", len(m.Matches), len(m.Matches)))

	listRows := (height - 4) / 2
	start := 0
	if m.Cursor >= listRows {
		start = m.Cursor - listRows + 1
	}
	for i := start; i < len(m.Matches) && i < start+listRows; i++ {
		h := m.Matches[i]
		marker := "  "
		if i == m.Cursor {
			marker = "> "
		}
		env := h.Environment
		if env == "" {
			env = "-"
		}
		line(fmt.Sprintf("%s%s  %s  %s", marker, h.Name, h.PrimaryAddress(), env))
	}

	line(strings.Repeat("-", width))
	if h, ok := m.Selected(); ok {
		for _, l := range m.preview(h) {
			line(l)
		}
	}

	if m.Footer != "" {
		line(m.Footer)
	}
	line("tab: cycle address  enter: connect  esc: cancel")
	return b.String()
}

func (m Model) preview(h model.Host) []string {
	out := []string{h.Name}
	if len(h.Aliases) > 0 {
		out = append(out, "aliases:     "+strings.Join(h.Aliases, ", "))
	}
	env := h.Environment
	if env == "" {
		env = "-"
	}
	out = append(out, "environment: "+env)
	if h.OS != "" {
		out = append(out, "os:          "+h.OS)
	}
	var srcs []string
	for _, s := range h.Sources {
		t := s.Source + "/" + s.Scope
		if s.Stale {
			t += " (stale)"
		}
		srcs = append(srcs, t)
	}
	out = append(out, "sources:     "+strings.Join(srcs, ", "))
	if len(h.Labels) > 0 {
		out = append(out, "labels:      "+strings.Join(h.Labels, ", "))
	}
	out = append(out, "addresses (tab to cycle):")
	sel := m.addr[h.Name]
	for i, o := range AddrOptions(h) {
		marker := "  "
		if i == sel {
			marker = "> "
		}
		if o.Kind == "default" {
			out = append(out, marker+"default")
		} else {
			out = append(out, marker+o.Kind+" "+o.Value)
		}
	}
	return out
}

func clip(s string, width int) string {
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	r := []rune(s)
	return string(r[:width-1]) + "~"
}
