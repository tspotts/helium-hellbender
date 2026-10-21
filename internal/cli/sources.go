package cli

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

type scopeView struct {
	Scope       string     `json:"scope"`
	Status      string     `json:"status"`
	Stale       bool       `json:"stale"`
	Hosts       int        `json:"hosts"`
	LastAttempt *time.Time `json:"last_attempt"`
	LastSync    *time.Time `json:"last_sync"` // last success; null if never
	// LastDurationMS is the Sync duration of the last attempt; null if unknown.
	LastDurationMS *int64 `json:"last_duration_ms"`
	Error          string `json:"error,omitempty"`
}

type sourceView struct {
	Name     string     `json:"name"`
	Type     string     `json:"type"`
	Stale    bool       `json:"stale"`
	Hosts    int        `json:"hosts"`
	LastSync *time.Time `json:"last_sync"` // oldest last success across Scopes
	// LastDurationMS is the sum of its Scopes' Sync durations; null when none is known.
	LastDurationMS *int64      `json:"last_duration_ms"`
	Scopes         []scopeView `json:"scopes"`
}

// cmdSources runs `sshf sources [--json]`. It only reads the Cache.
func (a *app) cmdSources(args []string) int {
	asJSON := false
	for _, arg := range args {
		if arg != "--json" {
			return a.usage(fmt.Sprintf("sources: unexpected argument %q", arg))
		}
		asJSON = true
	}
	scopes, err := a.cache.Scopes()
	if err != nil {
		return a.fail(err)
	}
	fresh, err := syncer.LoadFreshness(a.cfg, a.cache, a.now())
	if err != nil {
		return a.fail(err)
	}

	views := []sourceView{}
	for _, src := range a.cfg.Sources {
		v := sourceView{Name: src.Name, Type: src.Type, Scopes: []scopeView{}}
		for _, s := range scopes {
			if s.Source != src.Name {
				continue
			}
			sv := scopeView{
				Scope: s.Scope, Status: s.Status, Stale: fresh.ScopeStale(model.ScopeKey{Source: s.Source, Scope: s.Scope}),
				Hosts: s.HostCount, Error: s.Error,
			}
			if s.SyncDuration != nil {
				ms := s.SyncDuration.Milliseconds()
				sv.LastDurationMS = &ms
				total := ms
				if v.LastDurationMS != nil {
					total += *v.LastDurationMS
				}
				v.LastDurationMS = &total
			}
			att := s.LastAttempt
			sv.LastAttempt = &att
			if !s.LastSuccess.IsZero() {
				ls := s.LastSuccess
				sv.LastSync = &ls
				if v.LastSync == nil || ls.Before(*v.LastSync) {
					v.LastSync = &ls
				}
			}
			v.Hosts += s.HostCount
			v.Scopes = append(v.Scopes, sv)
		}
		v.Stale = fresh.SourceStale(src.Name)
		views = append(views, v)
	}

	if asJSON {
		enc := json.NewEncoder(a.out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(views); err != nil {
			return a.fail(err)
		}
		return ExitOK
	}

	tw := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "SOURCE\tTYPE\tSCOPE\tLAST-SYNC\tDURATION\tSTALE\tHOSTS\tLAST-ERROR")
	for _, v := range views {
		if len(v.Scopes) == 0 {
			fmt.Fprintf(tw, "%s\t%s\t-\tnever\t-\t-\t0\t-\n", v.Name, v.Type)
		}
		for _, s := range v.Scopes {
			last := "never"
			if s.LastSync != nil {
				last = s.LastSync.Local().Format("2006-01-02 15:04")
			}
			dur := "-"
			if s.LastDurationMS != nil {
				d := time.Duration(*s.LastDurationMS) * time.Millisecond
				dur = formatSyncDuration(&d)
			}
			isStale := "no"
			if s.Stale {
				isStale = "yes"
			}
			msg := s.Error
			if msg == "" {
				msg = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\n", v.Name, v.Type, s.Scope, last, dur, isStale, s.Hosts, msg)
		}
	}
	tw.Flush()
	return ExitOK
}

// formatSyncDuration renders a Sync duration for the table: whole
// milliseconds under a second, tenths of a second under a minute, then
// minutes and seconds. nil (unknown) is "-".
func formatSyncDuration(d *time.Duration) string {
	if d == nil {
		return "-"
	}
	ms := d.Milliseconds()
	switch {
	case ms < 1000:
		return fmt.Sprintf("%dms", ms)
	case ms < 59_950:
		return fmt.Sprintf("%.1fs", float64(ms)/1000)
	default:
		secs := (ms + 500) / 1000
		return fmt.Sprintf("%dm%02ds", secs/60, secs%60)
	}
}
