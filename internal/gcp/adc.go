package gcp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// NewClient returns a Client authenticated with the user's gcloud Application
// Default Credentials. SSHF_GCP_ENDPOINT, when set, replaces both API hosts
// (used by the end-to-end tests to point at an in-process fake).
func NewClient() *Client {
	return &Client{
		HTTP:     &http.Client{Timeout: 60 * time.Second},
		Endpoint: strings.TrimRight(os.Getenv("SSHF_GCP_ENDPOINT"), "/"),
		Token:    adcToken(),
	}
}

// adcToken shells out to gcloud once and reuses the token for the whole
// Sync (tokens live about an hour). sshf stores no credentials.
func adcToken() func(context.Context) (string, error) {
	var (
		mu  sync.Mutex
		tok string
		err error
		got bool
	)
	return func(ctx context.Context) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if got {
			return tok, err
		}
		out, e := exec.CommandContext(ctx, "gcloud", "auth", "application-default", "print-access-token").Output()
		got = true
		if e != nil {
			msg := e.Error()
			if ee, ok := e.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
				msg = strings.TrimSpace(string(ee.Stderr))
			}
			err = fmt.Errorf("gcloud application-default credentials unavailable: %s (run `gcloud auth application-default login`)", msg)
			return "", err
		}
		tok = strings.TrimSpace(string(out))
		return tok, nil
	}
}
