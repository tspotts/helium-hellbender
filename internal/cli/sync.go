package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/tspotts/helium-hellbender/internal/lock"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

// cmdSync runs `hh sync [--background] [source...]`. --background is the
// detached auto-sync: it exits silently if another sync holds the lock, only
// syncs Stale Scopes that are not backed off, and logs to the state dir.
func (a *app) cmdSync(args []string) int {
	background := false
	var names []string
	for _, arg := range args {
		if arg == "--background" {
			background = true
		} else if isFlag(arg) {
			return a.usage(fmt.Sprintf("sync: unknown flag %q", arg))
		} else {
			names = append(names, arg)
		}
	}
	known := map[string]bool{}
	for _, s := range a.cfg.Sources {
		known[s.Name] = true
	}
	for _, n := range names {
		if !known[n] {
			return a.usage(fmt.Sprintf("unknown source %q", n))
		}
	}

	if background {
		l, ok, err := lock.TryAcquire(lockPath())
		if err != nil {
			return a.fail(err)
		}
		if !ok {
			return ExitOK
		}
		defer l.Release()
		if err := os.MkdirAll(filepath.Dir(logPath()), 0o755); err == nil {
			if logf, err := os.Create(logPath()); err == nil {
				defer logf.Close()
				a.out, a.err = logf, logf
			}
		}
		reports, err := syncer.SyncDue(a.cfg, a.cache, a.now())
		if err != nil {
			return a.fail(err)
		}
		code := a.printReports(a.out, reports, false)
		if len(reports) > 0 {
			a.printDropped(a.out, reports)
		}
		return code
	}

	l, waited, code := a.acquireForeground()
	if l == nil {
		return code
	}
	defer l.Release()
	if waited {
		// The sync we waited for has just filled the Cache.
		return ExitOK
	}
	var reports []syncer.Report
	var err error
	timed := isTerminal(a.err)
	started := a.now()
	if timed {
		prog := newSyncProgress(a.err, a.now)
		stop := make(chan struct{})
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			t := time.NewTicker(100 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-t.C:
					prog.tick()
				case <-stop:
					return
				}
			}
		}()
		reports, err = syncer.SyncProgress(a.cfg, a.cache, names, started, prog.update)
		close(stop)
		<-stopped
		prog.finish()
	} else {
		reports, err = syncer.Sync(a.cfg, a.cache, names, a.now())
	}
	if err != nil {
		return a.fail(err)
	}
	code = a.printReports(a.out, reports, timed)
	a.printDropped(a.out, reports)
	if timed {
		fmt.Fprintf(a.out, "total: %s\n", syncer.FormatDuration(a.now().Sub(started)))
	}
	return code
}

// printReports prints one summary per Source, with its runtime when timed:
// the runtime varies run to run, so it stays out of output a script reads.
func (a *app) printReports(w io.Writer, reports []syncer.Report, timed bool) int {
	code := ExitOK
	for _, r := range reports {
		if timed {
			fmt.Fprintln(w, r.TimedLine())
		} else {
			fmt.Fprintln(w, r.Line())
		}
		if !r.OK() {
			code = ExitScopeFailed
		}
	}
	return code
}

// printDropped prints the one aggregated line for Hosts no Observation names,
// among the Sources of reports. It is a warning only: it never changes the
// exit status.
func (a *app) printDropped(w io.Writer, reports []syncer.Report) {
	d, err := syncer.DroppedHosts(a.cache, reports)
	if err != nil {
		return
	}
	if line := syncer.DroppedLine(d); line != "" {
		fmt.Fprintln(w, line)
	}
}

// acquireForeground takes the sync lock, waiting (and saying so) if another
// sync holds it. Ctrl-C while waiting returns a nil lock and exit code 130.
func (a *app) acquireForeground() (l *lock.Lock, waited bool, code int) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	l, waited, err := lock.Acquire(ctx, lockPath(), func() {
		fmt.Fprintln(a.err, "hh: sync in progress, waiting...")
	})
	switch {
	case errors.Is(err, context.Canceled):
		return nil, waited, ExitInterrupted
	case err != nil:
		return nil, waited, a.fail(err)
	}
	return l, waited, ExitOK
}
