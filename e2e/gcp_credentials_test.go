package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

var gcpProjectConfig = `[[source]]
name = "gcp"
type = "gcp"
projects = ["proj-a"]
` + gcpT()

const adcLoginHint = "gcloud auth application-default login"

// gcpCredEnv is an env with the fake GCP API, one project and one Host, and
// no credentials configured: each test chooses where they come from.
func gcpCredEnv(t *testing.T) (*env, *fakeGCP) {
	t.Helper()
	e := newEnv(t)
	f := newFakeGCP(t)
	e.gcpEnvNoCredentials(f)
	e.writeConfig(gcpProjectConfig)
	f.set("proj-a", 200, gcpItems("", map[string][]string{
		"us-c1-a": {gcpInstance("web-1", "us-c1-a", "10.0.0.1", "prod")},
	}))
	return e, f
}

func adcWithRefreshToken(tok string) string {
	return strings.Replace(adcAuthorizedUser, "test-refresh-token", tok, 1)
}

func TestGCPSyncReadsGcloudsWellKnownCredentialsFile(t *testing.T) {
	t.Parallel()
	e, f := gcpCredEnv(t)
	e.writeFile(filepath.Join(".config", "gcloud", "application_default_credentials.json"), adcAuthorizedUser)

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	contains(t, r.stdout, "gcp: ok (1 scopes, 1 hosts)")
	if len(f.tokens) != 1 {
		t.Errorf("token requests = %d, want 1", len(f.tokens))
	}
}

func TestGCPSyncHonoursCloudsdkConfig(t *testing.T) {
	t.Parallel()
	e, f := gcpCredEnv(t)
	dir := filepath.Dir(e.writeFile(filepath.Join("custom-gcloud", "application_default_credentials.json"), adcWithRefreshToken("from-cloudsdk-config")))
	e.extraEnv = append(e.extraEnv, "CLOUDSDK_CONFIG="+dir)
	// The default location holds a different login that must not be used.
	e.writeFile(filepath.Join(".config", "gcloud", "application_default_credentials.json"), adcWithRefreshToken("from-home"))

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if len(f.tokens) != 1 || f.tokens[0].form.Get("refresh_token") != "from-cloudsdk-config" {
		t.Errorf("token requests = %+v, want one with the CLOUDSDK_CONFIG refresh token", f.tokens)
	}
}

func TestGCPApplicationCredentialsVariableBeatsGcloudsFile(t *testing.T) {
	t.Parallel()
	e, f := gcpCredEnv(t)
	e.writeFile(filepath.Join(".config", "gcloud", "application_default_credentials.json"), adcWithRefreshToken("from-home"))
	e.extraEnv = append(e.extraEnv, "GOOGLE_APPLICATION_CREDENTIALS="+e.writeFile("explicit.json", adcWithRefreshToken("from-variable")))

	r := e.runC("sync")
	if r.code != 0 {
		t.Fatalf("sync: %+v", r)
	}
	if len(f.tokens) != 1 || f.tokens[0].form.Get("refresh_token") != "from-variable" {
		t.Errorf("token requests = %+v, want one with the GOOGLE_APPLICATION_CREDENTIALS refresh token", f.tokens)
	}
}

func TestGCPSyncWithoutCredentialsNamesTheLoginCommand(t *testing.T) {
	t.Parallel()
	e, f := gcpCredEnv(t)

	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("sync exit = %d, want 5: %+v", r.code, r)
	}
	contains(t, r.stdout, "gcp: failed")
	contains(t, r.stdout, "no Application Default Credentials found")
	contains(t, r.stdout, adcLoginHint)
	if len(f.tokens) != 0 || len(f.requests) != 0 {
		t.Errorf("hh called the API without credentials: tokens %v, requests %v", f.tokens, f.requests)
	}
}

func TestGCPSyncRejectsUnsupportedCredentialType(t *testing.T) {
	t.Parallel()
	e, f := gcpCredEnv(t)
	e.extraEnv = append(e.extraEnv, "GOOGLE_APPLICATION_CREDENTIALS="+e.writeFile("wif.json", `{"type":"external_account","audience":"//iam.googleapis.com/x"}`))

	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("sync exit = %d, want 5: %+v", r.code, r)
	}
	contains(t, r.stdout, `unsupported credentials type "external_account"`)
	contains(t, r.stdout, "authorized_user")
	contains(t, r.stdout, "service_account")
	if len(f.tokens) != 0 {
		t.Errorf("hh exchanged unsupported credentials: %v", f.tokens)
	}
}

func TestGCPRevokedLoginIsNamedAndKeepsOldData(t *testing.T) {
	t.Parallel()
	e, f := gcpCredEnv(t)
	e.extraEnv = append(e.extraEnv, "GOOGLE_APPLICATION_CREDENTIALS="+e.writeFile("adc.json", adcAuthorizedUser))
	if r := e.runC("sync"); r.code != 0 {
		t.Fatalf("first sync: %+v", r)
	}

	f.mu.Lock()
	f.tokenStatus = 400
	// Recorded 2026-10-23: HTTP 400 from oauth2.googleapis.com/token for an
	// authorized_user refresh token revoked with `gcloud auth application-default
	// revoke`. (A refresh token Google never issued answers
	// {"error":"invalid_grant","error_description":"Bad Request"}.)
	f.tokenBody = `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`
	f.mu.Unlock()

	r := e.runC("sync")
	if r.code != 5 {
		t.Fatalf("sync exit = %d, want 5: %+v", r.code, r)
	}
	contains(t, r.stdout, "gcp: failed")
	contains(t, r.stdout, "credentials expired or revoked")
	contains(t, r.stdout, adcLoginHint)

	r = e.runC("search", "--long", "web-1")
	contains(t, r.stdout, "web-1")
	contains(t, r.stdout, "(stale)")
}
