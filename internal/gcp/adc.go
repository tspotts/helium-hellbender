package gcp

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// NewClient returns a Client authenticated with the user's gcloud Application
// Default Credentials. In binaries built with -tags hhtest (the end-to-end
// tests), HH_GCP_ENDPOINT replaces both API hosts; see endpoint_hhtest.go.
func NewClient() *Client {
	return &Client{
		HTTP:     &http.Client{Timeout: 60 * time.Second},
		Endpoint: testEndpoint(),
		Token:    adcToken(),
	}
}

// adcToken shells out to gcloud once and reuses the token for the whole
// Sync (tokens live about an hour). hh stores no credentials.
func adcToken() func(context.Context) (string, error) {
	var (
		mu        sync.Mutex
		tok       string
		cachedErr error
		got       bool
	)
	return func(ctx context.Context) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if got {
			return tok, cachedErr
		}
		out, err := exec.CommandContext(ctx, "gcloud", "auth", "application-default", "print-access-token").Output()
		got = true
		if err != nil {
			msg := err.Error()
			if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
				msg = strings.TrimSpace(string(ee.Stderr))
			}
			cachedErr = fmt.Errorf("gcloud application-default credentials unavailable: %s (run `gcloud auth application-default login`)", msg)
			return "", cachedErr
		}
		tok = strings.TrimSpace(string(out))
		return tok, nil
	}
}
