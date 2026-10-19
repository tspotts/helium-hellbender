// Package inventory is the inventory Source: a small INI parser for Ansible
// inventories and plain hostname/IP lists.
package inventory

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Options name the host vars that supply environment and OS.
type Options struct {
	EnvironmentVar string
	OSVar          string
	// Due, when set, limits Fetch to files it accepts; the others are
	// reported as Skipped without being read.
	Due func(scope string) bool
}

var sectionRe = regexp.MustCompile(`^\[([^:\[\]]+)(?::(vars|children))?\]$`)

type hostEntry struct {
	name   string
	port   int
	vars   map[string]string
	groups map[string]bool
}

// Parse reads one inventory file. Unparseable lines are skipped and reported
// as warnings; the parse itself only fails on read errors.
func Parse(r io.Reader, opts Options) (obs []model.Observation, warnings []string, err error) {
	hosts := map[string]*hostEntry{}
	var order []string
	groupHosts := map[string][]string{} // group -> direct member hosts
	groupChildren := map[string][]string{}
	groupVars := map[string]map[string]string{}

	section, kind := "ungrouped", ""
	sc := bufio.NewScanner(r)
	lineNo := 0
	warn := func(msg string) { warnings = append(warnings, fmt.Sprintf("line %d: %s", lineNo, msg)) }

	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(stripComment(sc.Text()))
		if line == "" {
			continue
		}
		if m := sectionRe.FindStringSubmatch(line); m != nil {
			section, kind = m[1], m[2]
			continue
		}
		switch kind {
		case "children":
			groupChildren[section] = append(groupChildren[section], line)
		case "vars":
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				warn("bad group var: " + line)
				continue
			}
			if groupVars[section] == nil {
				groupVars[section] = map[string]string{}
			}
			groupVars[section][strings.TrimSpace(k)] = unquote(strings.TrimSpace(v))
		default:
			fields, ferr := splitFields(line)
			if ferr != nil {
				warn(ferr.Error())
				continue
			}
			names, port, perr := expandHost(fields[0])
			if perr != nil {
				warn(perr.Error())
				continue
			}
			vars := map[string]string{}
			bad := false
			for _, f := range fields[1:] {
				k, v, ok := strings.Cut(f, "=")
				if !ok {
					warn("bad host var: " + f)
					bad = true
					break
				}
				vars[k] = unquote(v)
			}
			if bad {
				continue
			}
			for _, n := range names {
				h := hosts[n]
				if h == nil {
					h = &hostEntry{name: n, vars: map[string]string{}, groups: map[string]bool{}}
					hosts[n] = h
					order = append(order, n)
				}
				if port != 0 {
					h.port = port
				}
				for k, v := range vars {
					h.vars[k] = v
				}
				if !h.groups[section] {
					h.groups[section] = true
					groupHosts[section] = append(groupHosts[section], n)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, nil, err
	}

	// Group vars apply to direct members and members of child groups,
	// without overriding host vars.
	var members func(g string, seen map[string]bool) []string
	members = func(g string, seen map[string]bool) []string {
		if seen[g] {
			return nil
		}
		seen[g] = true
		out := append([]string(nil), groupHosts[g]...)
		for _, c := range groupChildren[g] {
			out = append(out, members(c, seen)...)
		}
		return out
	}
	allGroups := map[string]bool{}
	for g := range groupVars {
		allGroups[g] = true
	}
	for g := range groupChildren {
		allGroups[g] = true
	}
	var gnames []string
	for g := range allGroups {
		gnames = append(gnames, g)
	}
	sort.Strings(gnames)
	for _, g := range gnames {
		for _, n := range members(g, map[string]bool{}) {
			h := hosts[n]
			if h == nil {
				continue
			}
			for k, v := range groupVars[g] {
				if _, ok := h.vars[k]; !ok {
					h.vars[k] = v
				}
			}
		}
	}

	for _, n := range order {
		h := hosts[n]
		o := model.Observation{Name: n, Attributes: map[string]string{}}
		for g := range h.groups {
			if g != "ungrouped" && g != "all" {
				o.Labels = append(o.Labels, "group:"+g)
			}
		}
		sort.Strings(o.Labels)
		for k, v := range h.vars {
			o.Attributes[k] = v
		}
		if v, ok := h.vars["ansible_host"]; ok && v != "" {
			o.Addresses = append(o.Addresses, model.Address{Kind: model.KindAnsibleHost, Value: v})
		} else if net.ParseIP(n) != nil {
			o.Addresses = append(o.Addresses, model.Address{Kind: model.KindName, Value: n})
		}
		o.SSHUser = h.vars["ansible_user"]
		port := h.port
		if v, ok := h.vars["ansible_port"]; ok {
			if p, err := strconv.Atoi(v); err == nil {
				port = p
			}
		}
		o.SSHPort = port
		if opts.EnvironmentVar != "" {
			o.Environment = h.vars[opts.EnvironmentVar]
		}
		if opts.OSVar != "" {
			o.OS = h.vars[opts.OSVar]
		}
		obs = append(obs, o)
	}
	return obs, warnings, nil
}

func stripComment(s string) string {
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQuote != 0:
			if c == inQuote {
				inQuote = 0
			}
		case c == '"' || c == '\'':
			inQuote = c
		case (c == '#' || c == ';') && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		}
	}
	return s
}

// splitFields splits on whitespace, keeping quoted values together.
func splitFields(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQuote != 0:
			cur.WriteByte(c)
			if c == inQuote {
				inQuote = 0
			}
		case c == '"' || c == '\'':
			inQuote = c
			cur.WriteByte(c)
		case c == ' ' || c == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}
	if inQuote != 0 {
		return nil, fmt.Errorf("unterminated quote: %s", s)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out, nil
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

var rangeRe = regexp.MustCompile(`\[([^\[\]:]+):([^\[\]:]+)\]`)

// expandHost splits "host:port", "[v6]:port" and expands [01:03] ranges.
func expandHost(s string) (names []string, port int, err error) {
	host := s
	switch {
	case strings.HasPrefix(s, "["):
		end := strings.Index(s, "]")
		if end < 0 {
			return nil, 0, fmt.Errorf("bad host: %s", s)
		}
		host = s[1:end]
		if net.ParseIP(host) == nil {
			return nil, 0, fmt.Errorf("bad host: %s", s)
		}
		if rest := s[end+1:]; rest != "" {
			p, perr := strconv.Atoi(strings.TrimPrefix(rest, ":"))
			if !strings.HasPrefix(rest, ":") || perr != nil {
				return nil, 0, fmt.Errorf("bad port: %s", s)
			}
			port = p
		}
		return []string{strings.ToLower(host)}, port, nil
	case net.ParseIP(s) != nil:
		return []string{strings.ToLower(s)}, 0, nil
	}
	// strip range brackets before looking for :port
	masked := rangeRe.ReplaceAllString(s, "\x00")
	if i := strings.LastIndex(masked, ":"); i >= 0 {
		p, perr := strconv.Atoi(masked[i+1:])
		if perr != nil {
			return nil, 0, fmt.Errorf("bad port: %s", s)
		}
		port = p
		s = s[:len(s)-(len(masked)-i)]
	}
	names, err = expandRange(s)
	for i := range names {
		names[i] = strings.ToLower(names[i])
	}
	return names, port, err
}

func expandRange(s string) ([]string, error) {
	loc := rangeRe.FindStringSubmatchIndex(s)
	if loc == nil {
		if strings.ContainsAny(s, "[]") {
			return nil, fmt.Errorf("bad host pattern: %s", s)
		}
		return []string{s}, nil
	}
	pre, lo, hi, post := s[:loc[0]], s[loc[2]:loc[3]], s[loc[4]:loc[5]], s[loc[1]:]
	var mids []string
	if a, aerr := strconv.Atoi(lo); aerr == nil {
		b, berr := strconv.Atoi(hi)
		if berr != nil || b < a || b-a > 4096 {
			return nil, fmt.Errorf("bad range: %s", s)
		}
		width := 0
		if strings.HasPrefix(lo, "0") && len(lo) > 1 {
			width = len(lo)
		}
		for i := a; i <= b; i++ {
			mids = append(mids, fmt.Sprintf("%0*d", width, i))
		}
	} else if len(lo) == 1 && len(hi) == 1 && lo[0] <= hi[0] {
		for c := lo[0]; c <= hi[0]; c++ {
			mids = append(mids, string(c))
		}
	} else {
		return nil, fmt.Errorf("bad range: %s", s)
	}
	var out []string
	for _, m := range mids {
		rest, err := expandRange(post)
		if err != nil {
			return nil, err
		}
		for _, r := range rest {
			out = append(out, pre+m+r)
		}
	}
	return out, nil
}
