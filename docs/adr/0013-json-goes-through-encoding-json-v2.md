# JSON goes through encoding/json/v2, behind `internal/jsonx`

Status: Accepted

On 2026-11-08 every use of `encoding/json` was migrated to `encoding/json/v2` and `encoding/json/jsontext`. The only measured gain was `cache/load`, about 4.90 ms to about 4.32 ms (about 12%, against a 10% bar). Nothing else moved outside noise (`merge/hosts` is about 2% slower). We migrated anyway because v1 is now a compatibility layer written on top of v2, so new code on v1 would be code on the layer that is meant to be replaced, and because v2's strictness (duplicate names and invalid UTF-8 are errors) found no defect in our recordings, which is the evidence that it costs us nothing here.

The decisions that are hard to reverse and surprising without context:

- **v2's decoding and v1's bytes, through one package.** `internal/jsonx` is the only place that sets v2 options. `jsonx.Marshal` reproduces v1's output (sorted map keys, nil slices and maps as `null`, HTML and JS escaping) because fingerprints are hashed and cached, golden files must not change, and ADR 0011 makes a changed fingerprint mark every Scope stale once. Every byte-sensitive marshal site needed the same options, so they live in one place rather than at each call site.
- **Numbers stay exact.** v2 has no `UseNumber`, and decoding a number into `any` gives a float64, so `9999999999999999999` becomes `1e+19`. `jsonx.Unmarshal` installs an unmarshaler for `any` that yields `jsonx.Number`, so digits survive at any depth. `internal/gcp`, `internal/relbase` and `internal/sample` have tests that pin this, written against v1 first.
- **Field names are case-sensitive, so every decoded struct field carries a `json` tag.** v1 matched `projectId` to a field called `ProjectID`; v2 does not, and the field is silently empty. Tests that decode into untagged structs can pass vacuously. `jsonx.Unmarshal` returns an error when its target reaches a struct with an exported field that has no tag (`json:"-"` counts as a tag), so a missing tag fails in the first test that decodes into it instead of leaving a field empty.
- **`omitempty` becomes `omitzero` for ints and bools.** v2's `omitempty` omits only empty JSON values, so a 0 or false would be kept and the output would change.
- **`encoding/json` is not imported anywhere.** `json.RawMessage` is `jsontext.Value`; `NewEncoder`, `NewDecoder` and `MarshalIndent` are `MarshalWrite`, `UnmarshalRead` and `jsontext.WithIndent`.

## Considered options

- **Stay on v1.** Costs nothing now and v1 will keep working. Rejected because the speedup is real on the hot path and the migration was cheap once the number and tag hazards were known.
- **v2 defaults everywhere, patched per difference.** This was the first plan. In practice every site that reaches a hash, a cache or a golden file needed the same options, so the patches became `jsonx.Marshal`.
- **Migrate only the cache.** Rejected: two JSON packages in one repo, with different number and case rules, is worse than either.

## Consequences

- Anything that decodes JSON must go through `jsonx.Unmarshal` or `jsonx.UnmarshalRead`. Calling `json.Unmarshal` from v2 directly loses both the exact-number behaviour and the tag check.
- The tag check runs at decode time, once per type, so it only covers types that some test or run decodes into. It does not cover a struct built by hand and compared against a decode.
- `GOEXPERIMENT` is not needed on Go 1.27, so there is no build flag to carry. If v2's API changes in a later release, `internal/jsonx` is where it is absorbed.
- The prototype is kept on `prototype/json-v2` as the primary source for the measurements.
- `perf/baseline.json` was re-recorded on v2.
