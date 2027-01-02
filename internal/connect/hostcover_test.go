package connect

import (
	"sync/atomic"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// A name is covered when a `Match host <patterns> exec <command>` line of the
// ssh config matches it and the line has no other criterion: ssh then applies
// that block when the command succeeds, and the per-name probe would only run
// the command to find that out (ADR 0020). Anything else, or anything that
// cannot be read with certainty, is not covered, so the probe runs as before.
func TestHostCoverCovers(t *testing.T) {
	const exec = `Match host *.internal exec "step ssh check-host %h"` + "\n  ProxyCommand x\n"
	tests := []struct {
		name        string
		cfg         string
		passthrough []string
		host        string
		want        bool
	}{
		{"a Match host line with exec covers a name it matches", exec, nil, "web.example.internal", true},
		{"a short name is not covered: canonicalizing can change it", exec, nil, "web", false},
		{"a name the pattern does not match", exec, nil, "web.example.com", false},
		{"keywords are not case sensitive", "MATCH HOST *.internal EXEC \"x\"\n", nil, "web.example.internal", true},
		{"patterns are not case sensitive", "Match host *.INTERNAL exec x\n", nil, "web.example.internal", true},
		{"exec may come before host", "Match exec \"x\" host *.internal\n", nil, "web.example.internal", true},
		{"a quoted command may say host", "Match host *.internal exec \"test %h = host\"\n", nil, "web.example.internal", true},
		{"? is one character", "Match host web-0?.internal exec x\n", nil, "web-01.internal", true},
		{"? is not two", "Match host web-0?.internal exec x\n", nil, "web-010.internal", false},
		{"a list matches any of its patterns", "Match host a.internal,*.example.internal exec x\n", nil, "web.example.internal", true},
		{"a negated pattern of the list excludes", "Match host *.internal,!db*.internal exec x\n", nil, "db1.internal", false},
		{"a negated pattern leaves the others", "Match host *.internal,!db*.internal exec x\n", nil, "web1.internal", true},
		{"the second Match line covers it", "Match host *.com exec x\nMatch host *.internal exec x\n", nil, "web.internal", true},
		{"without exec the probe is cheap and exact, so it stays", "Match host *.internal\n  User a\n", nil, "web.internal", false},
		{"another criterion on the line stays", "Match host *.internal user root exec x\n", nil, "web.internal", false},
		{"originalhost stays", "Match originalhost *.internal exec x\n", nil, "web.internal", false},
		{"canonical stays", "Match host *.internal canonical exec x\n", nil, "web.internal", false},
		{"a negated exec stays", "Match host *.internal !exec x\n", nil, "web.internal", false},
		{"Match all stays", "Match all\n", nil, "web.internal", false},
		{"a Host block is not a cover", "Host *.internal\n  User a\n", nil, "web.internal", false},
		{"no Match line", "Host *\n  User a\n", nil, "web.internal", false},
		{"-F can change the files", exec, []string{"-F", "/x"}, "web.example.internal", false},
		{"an -o of Match can change them", exec, []string{"-o", "Match=host x"}, "web.example.internal", false},
		{"an -o of User cannot", exec, []string{"-o", "User=a"}, "web.example.internal", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{"config": tt.cfg})
			c := NewHostCover([]string{dir + "/config"}, tt.passthrough)
			if got := c.Covers(tt.host); got != tt.want {
				t.Errorf("Covers(%q) = %v, want %v", tt.host, got, tt.want)
			}
		})
	}
}

// An Include is followed, and one that cannot be followed, or a file that
// cannot be read, leaves nothing covered.
func TestHostCoverFollowsIncludes(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"config":         "Include conf.d/*\n",
		"conf.d/a":       "Match host *.internal exec x\n",
		"variable":       "Include $HOME/x\nMatch host *.internal exec x\n",
		"unreadable.dir": "",
	})
	if c := NewHostCover([]string{dir + "/config"}, nil); !c.Covers("web.internal") {
		t.Error("an Include of a file with a covering line did not cover")
	}
	if c := NewHostCover([]string{dir + "/variable"}, nil); c.Covers("web.internal") {
		t.Error("an Include that is not followed must leave nothing covered")
	}
	if c := NewHostCover([]string{dir + "/unreadable.dir/x/.."}, nil); c.Covers("web.internal") {
		t.Error("a file that cannot be read must leave nothing covered")
	}
	var none *HostCover
	if none.Covers("web.internal") {
		t.Error("a nil HostCover covers a name")
	}
}

// A covered name is not probed: it is reached by name, as a probe that finds
// the block would have said, and the caller is told so. A name that is not
// covered is probed as before.
func TestResolveSkipsTheProbeOfACoveredName(t *testing.T) {
	dir := writeFiles(t, map[string]string{"config": "Match host *.internal exec x\n"})
	var probes, assumed atomic.Int32
	probe := func(argv []string) ([]byte, error) {
		probes.Add(1)
		return []byte("hostname " + argv[len(argv)-1] + "\n"), nil
	}
	o := Options{
		Probe: probe, Baseline: NewBaseline(),
		Cover:     NewHostCover([]string{dir + "/config"}, nil),
		OnAssumed: func() { assumed.Add(1) },
	}
	covered := model.Host{Name: "web.example.internal", Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.1"}}}
	c, err := Resolve(covered, o)
	if err != nil {
		t.Fatal(err)
	}
	if c.Target != "web.example.internal" {
		t.Errorf("target %q, want the name", c.Target)
	}
	if probes.Load() != 0 || assumed.Load() != 1 {
		t.Errorf("probes %d, assumed %d; want 0 and 1", probes.Load(), assumed.Load())
	}

	other := model.Host{Name: "db.example.com", Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.2"}}}
	if _, err := Resolve(other, o); err != nil {
		t.Fatal(err)
	}
	if probes.Load() == 0 {
		t.Error("a name that is not covered was not probed")
	}
	if assumed.Load() != 1 {
		t.Errorf("assumed %d, want still 1", assumed.Load())
	}
}

// An Include under a Host or Match block is read by ssh only for a name that
// block matches. hh does not evaluate that condition, so a covering line in
// such a file must not cover anything: the probe runs as before. An Include
// under `Host *`, or before any block, applies to every name and is followed.
func TestHostCoverIgnoresAnIncludeUnderAConditionalBlock(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"conditional": "Host staging-*\n  Include inc\n",
		"matched":     "Match host *.other exec x\n  Include inc\n",
		"star":        "Host *\n  Include inc\n",
		"top":         "Include inc\nHost staging-*\n  User x\n",
		"inc":         "Match host *.internal exec x\n",
	})
	for _, f := range []string{"conditional", "matched"} {
		if c := NewHostCover([]string{dir + "/" + f}, nil); c.Covers("web.internal") {
			t.Errorf("%s: an Include under a conditional block covered a name", f)
		}
	}
	for _, f := range []string{"star", "top"} {
		if c := NewHostCover([]string{dir + "/" + f}, nil); !c.Covers("web.internal") {
			t.Errorf("%s: an Include that applies to every name did not cover", f)
		}
	}
}
