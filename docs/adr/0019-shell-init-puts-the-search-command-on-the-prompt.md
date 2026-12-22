# `hh shell-init` puts the Search command on the prompt

Status: Accepted

The Picker prints a Search command, but a program cannot write to its parent shell's prompt. `hh shell-init zsh|bash` prints shell code to `eval` that does the last step: an `hhq` function, and, only with `--key KEY`, a Shell widget bound to KEY. Both call the internal `hh __pick`, which opens the Picker and prints one line; the shell puts that line on the prompt (zsh `print -z` and `BUFFER`; bash `read -e -i` and `READLINE_LINE`).

Decisions that are surprising without context:

- **Shell code, not a terminal trick.** The alternative was to inject the line as keystrokes with `TIOCSTI`. Linux turned it off by default in 6.2 and it needs privileges elsewhere, so it would work on the maintainer's laptop and fail on a server. Shell code works wherever the shell does.
- **No default key.** The obvious keys are taken in both shells: Ctrl-G is `send-break` in zsh and `abort` in bash, and Ctrl-O is `accept-line-and-down-history` and `operate-and-get-next`. A default that silently replaces a habit is worse than one more argument. `^X^H` is unbound in both and is what the docs suggest. `hhq` needs no key, so the feature works with no binding at all.
- **The widget reads the prompt, in Go.** Seeding the Picker from `hh search devdb | wc -l` means splitting the line the way a shell does and keeping what follows the Terms. That is done once, in `hh __pick --prompt`, and tested there, rather than twice in zsh and bash, where bash has no safe way to parse quoting (`eval` would run what the user typed).
- **`__pick` always opens the Picker and never connects.** Plain `hh terms` connects when one Host matches, which would ssh from inside a command substitution with stdout captured. Enter on a Host therefore prints `hh <host>` for the prompt, and the user presses Enter again.
- **bash 3.2 gets a printed line, and no widget.** macOS ships bash 3.2, which has no `read -i` and does not let `bind -x` set `READLINE_LINE`. `hhq` falls back to printing the line there, and the `--key` binding is skipped. zsh has neither limit.
- **The scripts are not completion.** They live beside it in the binary but are separate: ADR 0001's rule that completion never reads the Cache does not apply, and `shell-init` itself reads nothing.
