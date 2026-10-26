// Command relbase is the demo environment's Relbase: the /mysqld endpoint,
// answering with the generated fleet's rows over plain HTTP on a loopback
// port. scripts/demo/env.sh starts it and stops it by removing its directory.
//
// It writes url (the complete /mysqld URL, written last, once it is
// listening) into -dir and exits when -dir is gone.
//
// UNVERIFIED: guessed shape (trimmed rows; the field names follow the
// recording in e2e/relbase_test.go).
package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "demo relbase server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("relbase", flag.ContinueOnError)
	dir := fs.String("dir", "", "state directory (required); the server exits when it is removed")
	data := fs.String("data", "", "JSON file holding the /mysqld answer")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" || *data == "" {
		return fmt.Errorf("usage: relbase -dir DIR -data MYSQLD.json")
	}
	body, err := os.ReadFile(*data)
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/mysqld", func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	go http.Serve(ln, mux)

	// url is written last, through a rename, so a reader never sees half of it.
	tmp := filepath.Join(*dir, "url.tmp")
	if err := os.WriteFile(tmp, []byte("http://"+ln.Addr().String()+"/mysqld"), 0o644); err != nil {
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
