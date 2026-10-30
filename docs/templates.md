# Templates

A Template is a small expression in `config.toml` that derives a value from one Source's response for one Host: its name (`host_name`), its Merge keys (`keys`) or the text of its Source tile (`tile`). See [Configuration](configuration.md#the-tile-template) for what each key means. This page is the reference for the language they are written in.

Templates are Go [`text/template`](https://pkg.go.dev/text/template) strings. Multi-line Templates use TOML literal strings (`'''`), which take no escapes. `hh` runs them in a sandbox: they can read the response and call the functions below, and nothing else (no files, environment or network). [ADR 0006](adr/0006-user-templates-are-go-text-template-config-stays-toml.md) has the reasons.

Check your edits with `hh sample` and then `hh config check`, which renders every Template against saved Samples without a network.

## The data

Inside a Template, `.` is the Source's raw response for one Host, as decoded JSON (or the inventory host, for an `inventory` Source): a table is a map, an array is a list, and `.name` or `.labels.team` reads into them. `$` is always the whole response, which matters inside `range` and `with`, where `.` changes.

The examples on this page all render this one Host:

```json
{
  "name": "Web1.Corp.Example.com",
  "env": "PROD",
  "port": 22022,
  "ip": "10.0.0.5",
  "short": "web1",
  "zone": "https://www.googleapis.com/compute/v1/projects/my-proj/zones/us-central1-a",
  "tags": ["b", "A", "b", "c"],
  "labels": {"team": "db", "tier": "1"},
  "vitess": {
    "a": {"keyrange": "-80", "tablet": "primary"},
    "b": {"keyrange": "80-", "tablet": "replica"},
    "c": {"keyrange": "-80", "tablet": "replica"}
  }
}
```

Each example shows a Template and the `label=value` text it renders, which is what a `tile` reads (a `host_name` or one `keys` entry uses the same rules). The examples are `tile` text, so each starts a line with a label.

Rules that apply everywhere:

- **Missing is empty.** A key the response lacks, and a JSON `null`, render as empty text, never `<no value>`. An empty `host_name` takes no part in naming, an empty key is dropped and a `tile` line with an empty value shows no row. That is how a path missing for one Host blanks one row without failing anything.
- **Every function accepts a missing value** and gives empty, `0`, `false` or an empty list, never an error. This includes `index`, `slice` and `len`, which `hh` replaces for that reason (see below). The one error is a [`match`](#match) pattern that does not compile.
- **Lists print one value per line.** A function that returns a list, and a list from the response such as `.tags`, prints one value on each line when written bare. Put it in a `range` to give every line its own label (see [`range`](#range)); bare, only its first value gets a label.
- **A single-value Template takes the first non-empty line** of its output. A list-valued one (`keys`) reads one value per line, trimmed, with empty lines and duplicates dropped.
- **An unknown function is a config error** at load: `function "nosuch" not defined`.
- **Numbers keep their written digits** and compare as text, not as numbers: see [Comparing](#comparing-eq-ne-lt-le-gt-ge) and [`int`](#int).

## `hh` functions

The functions take the data last, so they pipe: `{{ .zone | basename }}` is `{{ basename .zone }}`, and `{{ .tags | sort | uniq }}` chains.

### `host_name`

`host_name` has no argument. It is the name this entry's `host_name` Template rendered for the Host, for use in `keys` and `tile`.

```
{{ qualified host_name }}
```

With `host_name = '{{ .name }}'` this key renders `web1.corp.example.com`. The usual use is the last entry of `keys`, so a Host's name links it to the same FQDN in other Sources.

### `lower`

`lower VALUE` is the value in lower case.

```
name={{ .name | lower }}
```

```
name=web1.corp.example.com
```

### `basename`

`basename VALUE` is everything after the last `/`. It turns a GCP resource URL into the name at its end.

```
zone={{ .zone | basename }}
```

```
zone=us-central1-a
```

A value with no `/` comes back unchanged, and a missing value is empty.

### `project_of`

`project_of VALUE` is the ID after `/projects/` in a GCP resource URL. A GCP instance has no project field, so this is how a Template reads it from `zone` or `machineType`.

```
project={{ .zone | project_of }}
```

```
project=my-proj
```

A value without `/projects/` gives empty.

### `qualified`

`qualified VALUE` is the value trimmed, lower-cased and without a trailing dot, when it is an IP address or a dotted name. Otherwise it is empty. A short name such as `web1` could be anyone's, so it links nothing: use `qualified` for every entry in `keys`, or two unrelated Hosts both called `web1` merge into one.

```
a={{ qualified .name }}
b={{ qualified .ip }}
c=[{{ qualified .short }}]
d={{ qualified "Web1.Corp.Example.com." }}
```

```
a=web1.corp.example.com
b=10.0.0.5
c=[]
d=web1.corp.example.com
```

The brackets in `c` only make the empty result visible: `c={{ qualified .short }}` alone has no value, so it gives no row.

### `pluck`

`pluck KEY MAP` reads a table of tables and gives the value of `KEY` from each inner table, as a list, in the outer table's sorted key order. An inner table without the key, or with `null` there, is skipped.

```
{{ range pluck "keyrange" .vitess }}kr={{ . }}
{{ end }}
```

```
kr=-80, 80-, -80
```

(A label on several lines is one row with several values; they are shown here separated by commas.) Combine with [`uniq`](#uniq) and [`sort`](#sort) for the distinct values:

```
{{ range pluck "keyrange" .vitess | uniq }}kr={{ . }}
{{ end }}
```

```
kr=-80, 80-
```

### `keys`

`keys MAP` is the table's keys as a list, sorted. Ranging over a table directly (`range $k, $v := .labels`) is also sorted by key, so `keys` matters when you want the keys for another lookup with `index`.

```
{{ range sort (keys .labels) }}{{ . }}={{ index $.labels . }}
{{ end }}
```

```
team=db
tier=1
```

A value that is not a table gives an empty list.

### `values`

`values MAP` is the table's values as a list, in the order of [`keys`](#keys). It is for a flat table of text or numbers; a value that is itself a table prints as Go's `map[...]`, so for a table of tables use [`pluck`](#pluck) to pick one field from each.

```
{{ range values .labels }}label={{ . }}
{{ end }}
```

```
label=db, 1
```

A value that is not a table gives an empty list.

### `sort`

`sort LIST` orders the values case-insensitively, byte order breaking ties, so `A` sorts before `b` and `b` before `C`. The values are read as text, so `10` sorts before `9`: use [`sort_num`](#sort_num) for numbers, and [`reverse`](#reverse) after either for a descending order.

```
{{ range .tags | sort }}tag={{ . }}
{{ end }}
```

```
tag=A, b, b, c
```

### `uniq`

`uniq LIST` drops repeated values and keeps the first occurrence of each, in order. It does not sort, and it is case-sensitive (`A` and `a` are two values). Write `sort | uniq` for sorted, distinct values.

```
{{ range .tags | sort | uniq }}tag={{ . }}
{{ end }}
```

```
tag=A, b, c
```

### `index`

`index VALUE KEY...` reads into a table by key or a list by position, and repeating keys reads deeper. It replaces Go's `index`, which fails on a missing value: here a missing value, an absent key and a position out of range all give empty. Positions count from 0, and a position in text is a character, so `{{ index "héllo" 1 }}` is `é`.

```
first={{ index .tags 0 }}
past=[{{ index .tags 9 }}]
team={{ index .labels "team" }}
deep={{ index .vitess "a" "keyrange" }}
gone=[{{ index .nothing "x" "y" }}]
```

```
first=b
past=[]
team=db
deep=-80
gone=[]
```

Use `index` when a key is not a valid field name, such as `role-kind`: `{{ index .labels "role-kind" }}` (`.labels.role-kind` does not load). Inside a `range`, reach the response through `$`: `{{ index $.labels . }}`.

### `slice`

`slice VALUE [FROM [TO]]` is a part of a list or text, positions counting from 0 and `TO` not included. Positions in text are characters, so a slice never cuts one in half. It replaces Go's `slice`: a missing value or a bound out of range gives empty instead of an error.

```
{{ range slice .tags 1 3 }}tag={{ . }}
{{ end }}
head={{ slice .name 0 4 }}
```

```
tag=A, b
head=Web1
```

`slice .tags 2 9` runs past the end of a four-item list and gives empty.

### `len`

`len VALUE` is the number of items in a list, entries in a table or characters in text (`é` is one), and `0` for a missing value. It replaces Go's `len`, which fails on a missing value.

```
tags={{ len .tags }}
labels={{ len .labels }}
none={{ len .nothing }}
```

```
tags=4
labels=2
none=0
```

### `upper`

`upper VALUE` is the value in upper case. `hh` lower-cases names itself where it matches them, so `upper` is for what you show.

```
short={{ .short | upper }}
```

```
short=WEB1
```

### `short_name`

`short_name VALUE` is the first label of a dotted name: `web1` from `web1.corp.example.com`. A trailing dot is ignored, a name with no dot comes back as it is, and an IP address is left whole (`10.0.0.5` is not `10`). The case is kept: pipe it through `lower` to match `qualified`.

```
name={{ short_name .name }}
ip={{ short_name .ip }}
```

```
name=Web1
ip=10.0.0.5
```

### `int`

`int VALUE` is a number as a Go number, so it compares with `lt`, `gt` and `eq` (the response's own numbers do not: see [Comparing](#comparing-eq-ne-lt-le-gt-ge)). It reads a number, numeric text such as `"42"` and a fraction (`1.9` is `1`). Anything else, and a missing value, is `0`.

```
ssh={{ eq (int .port) 22 }}
unprivileged={{ gt (int .port) 1023 }}
```

```
ssh=false
unprivileged=true
```

### `reverse`

`reverse LIST` is the list back to front. Put it after [`sort`](#sort) or [`sort_num`](#sort_num) for a descending order.

```
{{ range .tags | sort | uniq | reverse }}tag={{ . }}
{{ end }}
```

```
tag=c, b, A
```

### `sort_num`

`sort_num LIST` orders numbers by value, so `9` comes before `10` (`sort` reads them as text and puts `10` first). Values that are not numbers follow, in `sort` order. Numeric text such as `"9"` counts as a number.

```
{{ range split "," "10,9,100,n/a" | sort_num }}n={{ . }}
{{ end }}
```

```
n=9, 10, 100, n/a
```

### `first`

`first LIST` is the first value, or empty for an empty or missing list.

```
lowest={{ .tags | sort | first }}
```

```
lowest=A
```

### `last`

`last LIST` is the last value, or empty for an empty or missing list.

```
highest={{ .tags | sort | last }}
```

```
highest=c
```

### `join`

`join SEPARATOR LIST` is the values on one line, with the separator between them. Use it for one value that should read as a list. A label written once per value (with `range`) is a row with several values, which the Picker lays out for you.

```
tags={{ .tags | sort | uniq | join ", " }}
```

```
tags=A, b, c
```

### `split`

`split SEPARATOR VALUE` cuts text at each separator into a list. Empty or missing text is an empty list, not a list of one empty value.

```
{{ range split "." .name }}part={{ . }}
{{ end }}
```

```
part=Web1, Corp, Example, com
```

Read one part with `index`: `{{ index (split "." .name) 1 }}` is `Corp`. Use [`short_name`](#short_name) for the first.

### `trim_prefix`

`trim_prefix PREFIX VALUE` is the value without the prefix, if it starts with it. Otherwise it comes back unchanged.

```
host={{ .name | lower | trim_prefix "web" }}
```

```
host=1.corp.example.com
```

### `trim_suffix`

`trim_suffix SUFFIX VALUE` is the value without the suffix, if it ends with it. Otherwise it comes back unchanged.

```
host={{ .name | lower | trim_suffix ".corp.example.com" }}
```

```
host=web1
```

### `replace`

`replace OLD NEW VALUE` replaces every OLD in the value with NEW. It matches text, not a pattern.

```
dashed={{ .name | lower | replace "." "-" }}
```

```
dashed=web1-corp-example-com
```

### `contains`

`contains TEXT VALUE` is `true` when the value has TEXT in it, and `false` for a missing value. The match is case-sensitive.

```
{{ if contains "Corp" .name }}corp=yes{{ end }}
```

```
corp=yes
```

### `has_prefix`

`has_prefix PREFIX VALUE` is `true` when the value starts with PREFIX, and `false` for a missing value.

```
{{ if has_prefix "Web" .name }}role=web{{ else }}role=other{{ end }}
```

```
role=web
```

### `has_suffix`

`has_suffix SUFFIX VALUE` is `true` when the value ends with SUFFIX, and `false` for a missing value.

```
{{ if has_suffix ".com" .name }}public=yes{{ end }}
```

```
public=yes
```

### `match`

`match PATTERN VALUE` is `true` when a regular expression finds a match anywhere in the value, and `false` for a missing value. The syntax is [RE2](https://github.com/google/re2/wiki/Syntax), the one `exclude_hosts` uses, but a pattern is case-sensitive here: start it with `(?i)` to ignore case, and anchor it with `^` and `$` to match the whole value. A pattern that does not compile is a config error that fails the render, so `hh config check` shows it.

```
{{ if match "^web[0-9]+[.]" (lower .name) }}web=yes{{ end }}
{{ if match "(?i)^WEB" .name }}insensitive=yes{{ end }}
```

```
web=yes
insensitive=yes
```

In a TOML literal string (`'...'`) write the pattern as it is; in a basic string (`"..."`) double the backslashes.

## Go `text/template` features

`hh` adds nothing to the syntax: everything in Go's [`text/template`](https://pkg.go.dev/text/template) works except that the three functions above replace the built-in ones. This section covers what is useful here. The package documentation has the rest.

### Actions

`{{ ... }}` is an action, and anything outside it is copied as it is. Whitespace and newlines outside actions matter, because a `tile` is read line by line. `{{-` trims the whitespace before an action and `-}}` trims the whitespace after it, which keeps a multi-line Template tidy without adding blank lines:

```
{{- /* the labels, one row each */ -}}
{{ range $k, $v := .labels -}}
{{ $k }}={{ $v }}
{{ end }}
```

```
role-kind=x
team=db
tier=1
```

`{{/* ... */}}` is a comment and prints nothing. Blank lines never matter in a `tile`, since they are dropped.

### Pipelines

`|` hands the value on its left to the function on its right as that function's last argument. Parentheses group:

```
name={{ .name | lower | basename }}
tier={{ index .labels "tier" | printf "tier-%s" }}
```

```
name=web1.corp.example.com
tier=tier-1
```

### Fields

`.name` reads a key, and `.labels.team` reads a key inside one. A key that is missing renders empty at any depth: `{{ .nope.deeper }}` is empty, not an error. A key that is not a valid name (it has a `-`, say) cannot be written this way: `{{ .labels.role-kind }}` is a config error, `bad character U+002D '-'`. Use [`index`](#index) for those.

### `range`

`range` repeats its body for each item of a list or table. Inside it `.` is the item, so use `$` for the response.

```
{{ range .tags }}tag={{ . }}
{{ end }}
```

With two variables it gives the position or key and the item. A table is visited in sorted key order:

```
{{ range $i, $t := .tags }}tag{{ $i }}={{ $t }}
{{ end }}
{{ range $k, $v := .labels }}{{ $k }}={{ $v }}
{{ end }}
```

```
tag0=b
tag1=A
tag2=b
tag3=c
team=db
tier=1
```

`range` over a missing value, or an empty list, runs nothing. Add `{{ else }}` for what to show instead:

```
{{ range .nothing }}x={{ . }}
{{ else }}x=none
{{ end }}
```

```
x=none
```

`{{ break }}` leaves the loop and `{{ continue }}` skips to the next item, usually inside an `if`:

```
{{ range .tags }}{{ if eq . "b" }}{{ continue }}{{ end }}tag={{ . }}
{{ end }}
```

```
tag=A, c
```

`range` also counts: `{{ range 3 }}{{ . }}{{ end }}` prints `012`.

### `if`, `else if`, `else`

`if` runs its body when the value is true. These are **false**: a missing value, `null`, `false`, `0`, an empty string, an empty list and an empty table. Everything else is true.

```
{{ if .env }}env={{ .env }}{{ else }}env=unknown{{ end }}
```

```
env=PROD
```

A chain reads in order:

```
{{ if eq .env "PROD" }}tier=1{{ else if eq .env "STAGE" }}tier=2{{ else }}tier=3{{ end }}
```

A common use is a fallback in `host_name`: use one field and, if it is missing, another.

```
host_name = '{{ if .fqdn }}{{ .fqdn }}{{ else }}{{ .name }}{{ end }}'
```

### `with`

`with VALUE` runs its body with `.` set to the value, and skips it when the value is false (the rules above). It saves repeating a long path, and it drops the whole row when the value is missing:

```
{{ with .labels }}team={{ .team }}{{ end }}
{{ with .nothing }}x={{ . }}{{ else }}x=none{{ end }}
```

```
team=db
x=none
```

### Variables

`$name := VALUE` keeps a value for later, in the block it is written in. Use it to carry a value into a `range`, where `.` has changed:

```
{{ $host := .short }}{{ range .tags | uniq }}{{ $host }}-{{ . }}={{ . }}
{{ end }}
```

```
web1-b=b
web1-A=A
web1-c=c
```

`=` instead of `:=` changes a variable already made.

### Comparing: `eq`, `ne`, `lt`, `le`, `gt`, `ge`

These compare two values. `eq` also takes several and is true when the first equals any of the others:

```
prod={{ eq .env "PROD" }}
other={{ ne .env "PROD" }}
listed={{ eq .env "STAGE" "PROD" }}
```

```
prod=true
other=false
listed=true
```

Comparing a missing value with text is `false`, not an error. **Numbers in a response are not Go numbers**: they keep their written digits, so `eq .port 22022` and `lt .port 100` fail with `incompatible types for comparison: json.Number and int`, and the Template fails to render. Compare the text, or turn the number into a Go number with [`int`](#int):

```
port_is_ssh={{ eq (print .port) "22022" }}
privileged={{ lt (int .port) 1024 }}
```

`len` is a Go number, so comparing a count with a number works: `{{ gt (len .tags) 3 }}` is `true`.

### Combining: `and`, `or`, `not`

`and` is the first false argument, or the last argument when none is false. `or` is the first true argument, or the last. `not` flips one value. Each tests a value as `if` does, so a missing value is false:

```
{{ if and .env (eq (lower .env) "prod") }}prod=yes{{ end }}
{{ if or .fqdn .name }}named=yes{{ end }}
{{ if not .nothing }}nothing=absent{{ end }}
```

```
prod=yes
named=yes
nothing=absent
```

`and` and `or` only evaluate as far as they need to, so `and .labels .labels.team` is safe when `labels` is missing.

### Printing: `print`, `printf`, `println`

`print` joins its arguments (with a space between two that are both not text), and `printf` formats with Go's [`fmt` verbs](https://pkg.go.dev/fmt#hdr-Printing). Both are most useful for building a value out of several fields:

```
addr={{ printf "%s:%v" .short .port }}
label={{ print .name "-" .port }}
quoted={{ .name | printf "%q" }}
```

```
addr=web1:22022
label=Web1.Corp.Example.com-22022
quoted="Web1.Corp.Example.com"
```

Use `%s` or `%v`: every number in a response is text to `printf`, so `%d` prints `%!d(json.Number=22022)`. **A missing value handed to `print` or `printf` prints as `<nil>`**, not as empty, so check it first with `if` or `with` when it may be absent. (A bare `{{ .nothing }}` is empty, as everywhere else.)

### Escaping: `html`, `js`, `urlquery`

`urlquery` escapes text for a URL query (`{{ urlquery "a b&c" }}` is `a+b%26c`), `html` escapes `<`, `>`, `&` and quotes, and `js` escapes for a JavaScript string. `urlquery` is the one that is useful here, for building a link into another system in a `tile`:

```
link=https://example.com/search?q={{ urlquery .name }}
```

### Named blocks: `define`, `template`, `block`

`{{ define "name" }}...{{ end }}` names a piece of Template and `{{ template "name" VALUE }}` runs it with `.` set to the value, so a piece used in several places is written once. It works inside one Template only: a `host_name`, a `keys` entry and a `tile` are separate Templates and cannot share a definition.

```
{{ define "owner" }}{{ .team }}{{ end }}team={{ template "owner" .labels }}
```

```
team=db
```

### Not useful here

`call` calls a function stored in the data, and the response is only text, numbers, lists and tables, so there is nothing to call. A key or position of the wrong type for `index` gives empty, not an error, as everywhere else.

## Common recipes

A name that falls back to a short name:

```
host_name = '{{ if .fqdn }}{{ .fqdn | lower }}{{ else }}{{ .name | lower }}{{ end }}'
```

Keys from every address, without linking short names:

```
keys = [
'''{{ range .networkInterfaces }}{{ .networkIP }}
{{ range .accessConfigs }}{{ .natIP }}
{{ end }}{{ end }}''',
'{{ qualified host_name }}',
]
```

The distinct, sorted values of a field across a table of tables:

```
tile = '''
{{ range pluck "keyrange" .vitess | uniq | sort }}keyrange={{ . }}
{{ end }}'''
```

One heading with a row for each label:

```
tile = '''
[labels]
{{ range $k, $v := .labels }}{{ $k }}={{ $v }}
{{ end }}'''
```
