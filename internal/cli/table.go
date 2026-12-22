package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// writeNames writes the Names list: each Host's FQDN on a line of its own.
func writeNames(w io.Writer, hosts []model.Host) {
	for _, h := range hosts {
		fmt.Fprintln(w, h.Name)
	}
}

// writeTable writes the Long listing.
func writeTable(w io.Writer, hosts []model.Host) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tADDRESS\tSOURCES")
	for _, h := range hosts {
		var srcs []string
		for _, s := range h.Sources {
			n := s.Source
			if s.Stale {
				n += " (stale)"
			}
			srcs = append(srcs, n)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", h.Name, h.PrimaryAddress(), strings.Join(srcs, ","))
	}
	tw.Flush()
}
