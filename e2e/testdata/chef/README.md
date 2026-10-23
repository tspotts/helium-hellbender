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
