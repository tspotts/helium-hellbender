package picker

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
)

// Matched characters are drawn bold and underlined, which survives terminals
// and themes where colour does not.
const (
	hlOn  = "\x1b[1;4m"
	hlOff = "\x1b[22;24m"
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
	q := search.Parse(m.Query)
	var b strings.Builder
	line := func(s string) { b.WriteString(clip(s, width) + "\n") }
	// field writes prefix plus value with the query's matches in value marked,
	// clipped to the width as a whole.
	field := func(prefix, value string, subsequence bool) {
		room := width - utf8.RuneCountInString(prefix)
		if room < 0 {
			room = 0
		}
		b.WriteString(clip(prefix, width) + highlight(value, q.Highlight(value, subsequence), room) + "\n")
	}

	line("> " + m.Query)
	line(fmt.Sprintf("  %d/%d", len(m.Matches), len(m.Matches)))

	listRows := (height - 4) / 2
	start := 0
	if m.Cursor >= listRows {
		start = m.Cursor - listRows + 1
	}
	for i := start; i < len(m.Matches) && i < start+listRows; i++ {
		marker := "  "
		if i == m.Cursor {
			marker = "> "
		}
		field(marker, m.Matches[i].Name, true)
	}

	line(strings.Repeat("-", width))
	if h, ok := m.Selected(); ok {
		m.preview(h, field)
	}

	if m.Footer != "" {
		line(m.Footer)
	}
	line("enter: connect  esc: cancel")
	return b.String()
}

// preview writes the detail lines for h through field.
func (m Model) preview(h model.Host, field func(prefix, value string, subsequence bool)) {
	field("", h.Name, true)
	if len(h.Aliases) > 0 {
		field("aliases:     ", strings.Join(h.Aliases, ", "), true)
	}
	env := h.Environment
	if env == "" {
		env = "-"
	}
	field("environment: ", env, false)
	if v := attribute(h, "chef.policy_group"); v != "" {
		field("policy group: ", v, false)
	}
	if v := attribute(h, "chef.policy_name"); v != "" {
		field("policy name:  ", v, false)
	}
	if h.OS != "" {
		field("os:          ", h.OS, false)
	}
	var srcs []string
	for _, s := range h.Sources {
		t := s.Source + "/" + s.Scope
		if s.Stale {
			t += " (stale)"
		}
		srcs = append(srcs, t)
	}
	field("sources:     ", strings.Join(srcs, ", "), false)
	if len(h.Labels) > 0 {
		field("labels:      ", strings.Join(h.Labels, ", "), false)
	}
	if len(h.Addresses) > 0 {
		field("addresses:", "", false)
		for _, a := range h.Addresses {
			field("  "+a.Kind+" ", a.Value, false)
		}
	}
}

// attribute is the Host's value for key: the merged one, else any Source's.
func attribute(h model.Host, key string) string {
	if v := h.Attributes[key]; v != "" {
		return v
	}
	for _, s := range h.Sources {
		if v := s.Attributes[key]; v != "" {
			return v
		}
	}
	return ""
}

// highlight returns s clipped to width runes (with a trailing "~" when cut),
// with the runes marked in marks wrapped in the highlight style. Clipping
// happens before styling so an escape sequence is never cut.
func highlight(s string, marks []bool, width int) string {
	rs := []rune(s)
	cut := false
	if len(rs) > width {
		if width <= 0 {
			return ""
		}
		rs, marks, cut = rs[:width-1], marks[:width-1], true
	}
	var b strings.Builder
	on := false
	for i, r := range rs {
		if marks[i] != on {
			if marks[i] {
				b.WriteString(hlOn)
			} else {
				b.WriteString(hlOff)
			}
			on = marks[i]
		}
		b.WriteRune(r)
	}
	if on {
		b.WriteString(hlOff)
	}
	if cut {
		b.WriteString("~")
	}
	return b.String()
}

func clip(s string, width int) string {
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	r := []rune(s)
	return string(r[:width-1]) + "~"
}
