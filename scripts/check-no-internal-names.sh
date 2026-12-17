#!/usr/bin/env bash
# Fails when a tracked file looks like it names a real internal system. The
# repository is public: fixtures and docs use fake names only (see
# CODING_STANDARDS.md). The patterns are generic; they hold no real names.
set -euo pipefail
cd "$(dirname "$0")/.."

fail=0
scan() { # description, PCRE
  local hits
  hits=$(git grep -n -I -P "$2" -- . ':!scripts/check-no-internal-names.sh' || true)
  if [[ -n "$hits" ]]; then
    echo "check-no-internal-names: $1:" >&2
    echo "$hits" >&2
    fail=1
  fi
}

# A GCP internal FQDN is fine only for the fake projects the fixtures use.
scan "GCP internal FQDN with a project that is not a fake one" \
  '\.c\.(?!(example|acme|proj|p[0-9]?\b|helium-hellbender-)[a-z0-9-]*\.internal)[a-z0-9-]+\.internal'
scan "internal domain or Chef SaaS host" 'corp\.com|cloud\.com/|\.saas\.chef\.io'
scan "lowercase organisation name in an identifier" 'etsy(?!\.com)'

if ((fail)); then
  echo "Use a fake name (example.internal, proj, 192.0.2.0/24); see CODING_STANDARDS.md." >&2
  exit 1
fi
