package cli

import (
	"bytes"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/tspotts/helium-hellbender/internal/model"
)

// The progress output is pinned byte for byte per colour profile, including
// the empty styled runs a 0% or 100% bar writes. These bytes were captured
// from our own code before the styles left lipgloss, so they are not a
// recording of an external tool.
func TestProgressBytesPerProfile(t *testing.T) {
	const (
		colour = "\r\x1b[K\x1b[36m\x1b[m\x1b[2m░░░░░░░░░░░░░░░░░░░░░░░░\x1b[m   0%  0/3  <1ms" +
			"\r\x1b[K\x1b[32m✓\x1b[m chef       prod                 \x1b[2m0 hosts\x1b[m\n" +
			"\r\x1b[K\x1b[36m████████\x1b[m\x1b[2m░░░░░░░░░░░░░░░░\x1b[m  33%  1/3  <1ms" +
			"\r\x1b[K\x1b[31m✗\x1b[m chef       prod                 \x1b[2mboom\x1b[m\n" +
			"\r\x1b[K\x1b[36m████████████████\x1b[m\x1b[2m░░░░░░░░\x1b[m  66%  2/3  <1ms" +
			"\r\x1b[K\x1b[33m!\x1b[m chef       prod                 \x1b[2mboom\x1b[m\n" +
			"\r\x1b[K\x1b[36m████████████████████████\x1b[m\x1b[2m\x1b[m 100%  3/3  <1ms"
		ascii = "\r\x1b[K\x1b[m\x1b[m\x1b[2m░░░░░░░░░░░░░░░░░░░░░░░░\x1b[m   0%  0/3  <1ms" +
			"\r\x1b[K\x1b[m✓\x1b[m chef       prod                 \x1b[2m0 hosts\x1b[m\n" +
			"\r\x1b[K\x1b[m████████\x1b[m\x1b[2m░░░░░░░░░░░░░░░░\x1b[m  33%  1/3  <1ms" +
			"\r\x1b[K\x1b[m✗\x1b[m chef       prod                 \x1b[2mboom\x1b[m\n" +
			"\r\x1b[K\x1b[m████████████████\x1b[m\x1b[2m░░░░░░░░\x1b[m  66%  2/3  <1ms" +
			"\r\x1b[K\x1b[m!\x1b[m chef       prod                 \x1b[2mboom\x1b[m\n" +
			"\r\x1b[K\x1b[m████████████████████████\x1b[m\x1b[2m\x1b[m 100%  3/3  <1ms"
		plain = "\r\x1b[K░░░░░░░░░░░░░░░░░░░░░░░░   0%  0/3  <1ms" +
			"\r\x1b[K✓ chef       prod                 0 hosts\n" +
			"\r\x1b[K████████░░░░░░░░░░░░░░░░  33%  1/3  <1ms" +
			"\r\x1b[K✗ chef       prod                 boom\n" +
			"\r\x1b[K████████████████░░░░░░░░  66%  2/3  <1ms" +
			"\r\x1b[K!\x20chef       prod                 boom\n" +
			"\r\x1b[K████████████████████████ 100%  3/3  <1ms"
	)
	for _, c := range []struct {
		profile colorprofile.Profile
		want    string
	}{
		{colorprofile.TrueColor, colour},
		{colorprofile.ANSI256, colour},
		{colorprofile.ANSI, colour},
		{colorprofile.ASCII, ascii},
		{colorprofile.NoTTY, plain},
	} {
		t.Run(c.profile.String(), func(t *testing.T) {
			var buf bytes.Buffer
			p := newSyncProgress(&buf, func() time.Time { return time.Unix(1_700_000_000, 0) })
			p.profile = c.profile
			p.update(model.Progress{Source: "chef", Planned: 3})
			for _, status := range []string{model.StatusOK, model.StatusFailed, model.StatusPartial} {
				p.update(model.Progress{Source: "chef", Scope: model.ScopeResult{Scope: "prod", Status: status, Err: "boom"}})
			}
			if got := buf.String(); got != c.want {
				t.Errorf("bytes differ:\n got %q\nwant %q", got, c.want)
			}
		})
	}
}
