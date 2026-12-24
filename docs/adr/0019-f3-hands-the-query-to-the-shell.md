# F3 hands the Query to the shell through a wrapper function

Status: Accepted

F3 in the Picker closes it and gives the shell `hh search <Query>`, so a Query worked out on screen becomes a command to edit or script. `hh init <zsh|bash>` prints the shell function that makes this land on the prompt.

`init` is a new subcommand, so it joins the hand-written completion scripts of [ADR 0001](0001-hand-written-shell-completion.md). `hh search` is the command F3 builds, and prints the Names list of [ADR 0018](0018-search-prints-names-the-table-is-long.md).

Decisions that are surprising without context:

- **A shell function, because a child cannot edit its parent's prompt.** `hh` cannot write into the shell's line editor. The function runs `command hh`, then fills the prompt itself (`print -rz` in zsh). The alternative, a key binding that runs `hh` inside a widget, would stop `hh` from being typed and run like any command, and would not cover `hh web` that opens the Picker.
- **A file, not stdout.** `hh` often replaces itself with `ssh`, so the function cannot capture stdout. It sets `HH_PROMPT_FILE` and reads the file afterwards. With the variable unset, F3 prints the line to stdout and exits 0, so the key still does something without the function; a note on stderr says to run `hh init`.
- **Exit code 0.** F3 is a request for output, not a cancel (exit 1).
- **bash by terminal status report.** bash cannot fill the next prompt from a function. The function binds a readline macro to `ESC [ 0 n` and prints `ESC [ 5 n`, which a terminal answers with that sequence. It was tried only against a pty that answers the report, not in each terminal.
- **Only the Query is handed over.** A `user@` prefix, `--addr` and the `--` ssh arguments mean nothing to `hh search`, so they are dropped. F3 does nothing in the Help box and the Theme modal, which take every key.
- **Terms are quoted per term.** The Query is split on whitespace like Search does, and each term is single-quoted if it holds anything the shell would treat specially (`!`, `*`, `$`, a leading `=`). A term that starts with `-` follows a `--`, which `hh search` accepts so that such a term is not read as a flag.

See also [ADR 0020](0020-exec-runs-the-system-ssh-on-every-matching-host.md): F4 uses this same hand-off with an `hh exec` line instead of an `hh search` line.
