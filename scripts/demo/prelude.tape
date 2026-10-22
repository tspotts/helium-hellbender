# Shared hidden housekeeping: every demo tape runs `Source scripts/demo/prelude.tape`
# after the settings. The viewer sees an empty prompt, nothing of this.
# The demo environment (scratch home, config, synced fleet, fake ssh) is already
# in the shell's environment: scripts/demo/run.sh exports it before vhs starts.
Hide
Type "export PS1='$ '"
Enter
Type "clear"
Enter
Show
