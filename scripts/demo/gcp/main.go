// Command gcp is the demo environment's GCP API: the token endpoint and the
// Compute aggregated instance list, serving the generated fleet over plain
// HTTP on a loopback port. scripts/demo/env.sh starts it, points
// HH_GCP_ENDPOINT at it (honoured only by a binary built with -tags hhtest)
// and stops it by removing its directory.
//
// It writes url (written last, once it is listening) into -dir and exits when
// -dir is gone.
//
// UNVERIFIED: guessed shape (the instances imitate a partial listing; the
// token body follows the recording in e2e/gcp_test.go).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const tokenBody = `{"access_token":"demo-adc-token","expires_in":3599,"token_type":"Bearer"}`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "demo gcp server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("gcp", flag.ContinueOnError)
	dir := fs.String("dir", "", "state directory (required); the server exits when it is removed")
	instances := fs.String("instances", "", "JSON file holding {project: [instance...]}")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" || *instances == "" {
		return fmt.Errorf("usage: gcp -dir DIR -instances INSTANCES.json")
	}
	raw, err := os.ReadFile(*instances)
	if err != nil {
		return err
	}
	var byProject map[string][]map[string]any
	if err := json.Unmarshal(raw, &byProject); err != nil {
		return fmt.Errorf("%s: %w", *instances, err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(tokenBody))
	})
	const pre, post = "/compute/v1/projects/", "/aggregated/instances"
	mux.HandleFunc(pre, func(w http.ResponseWriter, r *http.Request) {
		project := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, pre), post)
		items := map[string]any{}
		for _, in := range byProject[project] {
			zone := fmt.Sprint(in["zone"])
			key := "zones/" + zone[strings.LastIndex(zone, "/")+1:]
			cur, _ := items[key].(map[string]any)
			if cur == nil {
				cur = map[string]any{"instances": []map[string]any{}}
				items[key] = cur
			}
			cur["instances"] = append(cur["instances"].([]map[string]any), in)
		}
		json.NewEncoder(w).Encode(map[string]any{"items": items})
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	go http.Serve(ln, mux)

	// url is written last, through a rename, so a reader never sees half of it.
	tmp := filepath.Join(*dir, "url.tmp")
	if err := os.WriteFile(tmp, []byte("http://"+ln.Addr().String()), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(*dir, "url")); err != nil {
		return err
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return nil
		case <-tick.C:
			if _, err := os.Stat(*dir); err != nil {
				return nil
			}
		}
	}
}
