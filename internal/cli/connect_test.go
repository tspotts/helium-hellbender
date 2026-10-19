package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

func TestChooseHost(t *testing.T) {
	hosts := []model.Host{{Name: "a"}, {Name: "b"}}
	var out bytes.Buffer
	h, ok := chooseHost(strings.NewReader("2\n"), &out, hosts)
	if !ok || h.Name != "b" {
		t.Errorf("got %v %v", h, ok)
	}
	for _, in := range []string{"0\n", "3\n", "x\n", ""} {
		if _, ok := chooseHost(strings.NewReader(in), &out, hosts); ok {
			t.Errorf("input %q accepted", in)
		}
	}
}
