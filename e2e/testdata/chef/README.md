# Chef test keys

THROWAWAY KEYS. They have no access to anything: they were generated for the
tests, are not registered with any Chef server, and protect nothing. Do not
reuse them and do not treat their presence in git as a leak.

- `test_client.pem`: 2048-bit RSA, PKCS#1. `test_client.pub.pem` is its public half.
- `test_client.pkcs8.pem`: the same key in PKCS#8.
- `test_ec.pem`: an EC key, to test that non-RSA keys are rejected.
- `test_encrypted.pem`: a passphrase-protected RSA key, to test that encrypted keys are rejected.
- `test_other.pem`: a second RSA key the fake server does not trust, for wrong-key tests.

# Recorded responses

`recorded/*.http` are sanitised recordings of a real Chef Server (Chef SaaS,
server API versions 0 to 2) made on 2026-10-23 with `scripts/chefrecord`, as
the status line, the response headers and the body. Hostnames, addresses,
policy names, the organisation and the project are replaced with fakes
(`example.internal`, `192.0.2.0/24`, `example-org`); the shapes, types and
nulls are as recorded, and `Date` is a fixed value.

- `first-page.http`: `*:*`, `start=0`. The real page had 703 rows for a
  request of `rows=1000` (the cause is not confirmed; stale index entries are
  the likely one). Stepping `start` by 1000, as `hh` does, loses no nodes: a
  walk stepping by the rows received (`chefrecord -count -by-received`, 18
  requests, overlapping pages) found the same 6350 distinct names as the walk
  by 1000 (9 requests), against a `total` of 8994. `total` was
  8977; here the rows are trimmed to five that show every null case, and
  `total` is kept. `fqdn` was null on every row.
- `empty-result.http`: a query that matches nothing.
- `bad-query.http`: `name:[`, answered 400.
- `percent-query.http`: `name:a%b` (sent as `%25`), answered 400 with the query
  echoed back decoded once.
  A `+` also survives: `name:a+[` (not recorded as a file) was echoed back as
  `name:a+[`, not with a space.
- `wrong-org.http`: an organisation that does not exist, answered 404.

Not recorded, so still `UNVERIFIED` where they appear: the 401 body, the
clock-skew message, a 403, 429 and 5xx answers, and the maximum `rows`.

# Recorded partial-search bodies

`recorded-partial/*.http` and the matching `*.request` are sanitised recordings
of Chef SaaS answering partial-search request bodies other than `SearchBody`,
made on 2026-10-27 with `scripts/chefrecord -body '<raw body>' -rows N` (ticket
#239). `*.request` is the raw body sent (query `*:*`, `start=0`); `*.http` is
the status line, headers and body. String values are replaced by `example-N`
tokens, integers of ten digits or more by 9s, lists are cut to three items and
rows to one or two, and the cookbook, attribute-layer and service-account hash
keys are renamed. Types, nulls, status codes and the `ERROR - ...` strings are
as recorded. `total` is kept.

The nodes on this server are policyfile nodes with a short automatic layer
(`gce`, `hostname`, `recipes`, `cookbooks`, `name`, ...) and `normal.tags`. A
sweep of 731 nodes found no boolean value anywhere, so a boolean result is
still UNVERIFIED.

- `two-element-string`, `three-element-number`: multi-element paths walk hashes.
- `through-string`, `through-string-deep`, `through-number`: a path through a
  scalar gives the string `ERROR - Attribute does not exist` with status 200.
- `through-list`, `through-empty-list`, `through-missing`, `empty-path`,
  `path-element-empty-string`: null.
- `list-nonempty`, `list-empty`, `list-of-hashes`, `hash`, `hash-nested`,
  `number`: lists, hashes and numbers come back as JSON, whole.
- `boolean-guess`: two paths that do not exist here; null, not a boolean.
- `layer-prefix`: `["automatic","hostname"]` is null; `["hostname"]` works.
- `forced-fields`: `role`, `recipe` and `run_list` are derived from the run
  list; `roles` is null.
- `dotted-attribute-name`: a hash key containing `.` and `@` is reachable as
  one array element; the single element `"gce.instance.zone"` is null.
- `empty-body`: `{}` returns whole nodes (`name`, `automatic`, ...), not
  `url`/`data` rows. `empty-body-named-null` is a body with a missing path.
- `dup-result-keys`: a repeated result key is not an error; the last wins.
- `non-string-element`, `non-array-value`, `nested-array-value`, `null-element`:
  400 with `Invalid value '...' for no_key`. `body-invalid-json`: 400 `invalid JSON`.
  `body-array` (a JSON array as the body): 500 `internal service error`.
