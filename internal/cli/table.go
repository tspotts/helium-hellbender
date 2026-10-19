package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/tspotts/helium-hellbender/internal/model"
)

func writeTable(w io.Writer, hosts []model.Host) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tADDRESS\tENV\tSOURCES")
	for _, h := range hosts {
		var srcs []string
		for _, s := range h.Sources {
			n := s.Source
			if s.Stale {
				n += " (stale)"
			}
			srcs = append(srcs, n)
		}
		env := h.Environment
		if env == "" {
			env = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", h.Name, h.PrimaryAddress(), env, strings.Join(srcs, ","))
	}
	tw.Flush()
}
