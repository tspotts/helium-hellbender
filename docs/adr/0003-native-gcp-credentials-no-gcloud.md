# Native GCP credentials: read Application Default Credentials directly, no gcloud

Status: Accepted

The GCP Source already called the Compute and Resource Manager APIs in-process; only the access token came from `gcloud auth application-default print-access-token`. It will now read the user's Application Default Credentials itself and exchange them at Google's token endpoint, like the Chef Source signs its own requests (ADR 0002). `hh` no longer needs `gcloud` installed, or on the `PATH` of a cron, launchd or systemd job, to Sync a GCP Scope. The Observations, Scope and `quota_project` handling are unchanged, so an upgrade does not make a GCP Scope Stale and the config needs no edit.

Decisions that are hard to reverse and surprising without context:

- **`hh` reads `gcloud`'s credentials file but never runs `gcloud`.** Users still run `gcloud auth application-default login` once. A login flow of our own (`hh auth login`) was rejected: it is a large, security-sensitive feature that would need its own OAuth client.
- **No fallback to `gcloud`.** With no usable credentials `hh` fails with an error naming `gcloud auth application-default login`. A fallback would keep the `PATH` dependency alive and double the code paths to test.
- **Lookup order is Google's, trimmed.** `GOOGLE_APPLICATION_CREDENTIALS`, then `gcloud`'s well-known file, whose directory `CLOUDSDK_CONFIG` relocates, as it does for `gcloud` itself. Only `authorized_user` credentials (refresh-token exchange) and `service_account` key files (RS256 JWT bearer grant) are supported. The metadata server, workload identity federation and impersonated credentials are rejected with an error naming the unsupported type.
- **Standard library only.** No `golang.org/x/oauth2`: both grants are a single POST, `crypto/rsa` signs the JWT, and `go.mod` stays free of Google libraries.
- **Memory only, never written back.** One token exchange per process, held in memory. A 401 mid-Sync re-mints once and retries, so a Sync that outlives the token's hour survives. `hh` stores no credentials and never rewrites `gcloud`'s file, so it cannot corrupt the user's login.
- **A revoked or expired login is named.** On `invalid_grant` the error says the credentials are expired and to log in again. The Scope fails as any other failed Scope does: old Cache data is kept and the Scope goes Stale.

## Consequences

Credential lookup and the token exchange are now `hh`'s to maintain. The `hhtest` endpoint override also has to cover the token endpoint, so the end-to-end tests drop the fake `gcloud`, point `GOOGLE_APPLICATION_CREDENTIALS` at a fixture, and assert the full token request. Token-response fixtures stay `UNVERIFIED` until a live smoke step records a real one. `scripts/smoke-live.sh` keeps using `gcloud` for its own `curl` probes: it is a developer script, not the shipped binary.
