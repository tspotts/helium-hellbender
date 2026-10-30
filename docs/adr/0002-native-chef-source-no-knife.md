# Native Chef Source: query the Chef Server directly, no knife

Status: Accepted

The Chef Source used to run `knife search node`. It now signs and sends the Chef Server partial-search request itself, in-process, like the Relbase and GCP Sources. We chose a self-contained binary over knife's auto-discovery and ecosystem: `hh` no longer depends on a third-party tool being installed, on the `PATH` of a cron or launchd job, or on a config it cannot see, and its tests drive a real HTTP server instead of a fake binary. The Observations, query semantics and Scope are unchanged, so an upgrade does not make a Chef Scope Stale.

Decisions that are hard to reverse and surprising without context:

- **No knife, and no fallback.** The `knife`, `config` and `chef_server_root` keys were removed outright and get the generic unknown-key error.
- **`knife.rb` is no longer read.** `hh` does not discover `~/.chef/config.rb` or `knife.rb`. A user whose `knife.rb` shadowed their credentials profile may now reach a different server or use a different key.
- **Explicit keys wholly override the profile.** Setting any of `client_name`, `client_key` or `chef_server_url` requires all three and never reads `~/.chef/credentials`; mixing in `profile` is an error. There is no field-by-field merge.
- **TLS is always verified.** There is no off switch: a profile with `:verify_none` is rejected, and a private CA is trusted through `ssl_ca_file`. No mutual TLS.
- **Hand-rolled signing.** Chef protocol 1.3 (RSA PKCS#1 v1.5 over SHA-256) on the standard library, with no Chef client library, because the available Go library is stale and pulls in a large dependency tree. The signer reproduces mixlib-authentication's own v1.3 test vector byte for byte (`internal/chef/mixlib_vector_test.go`), and the Chef SaaS front end additionally requires an `X-Chef-Version` header, or it answers an HTML 404 before authenticating.

## Consequences

Chef authentication, profile selection and TLS trust are now `hh`'s to maintain, and the config surface is its own (see `docs/configuration.md`). Encrypted client keys are unsupported, as they are in knife.
