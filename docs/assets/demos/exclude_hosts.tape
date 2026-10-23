# exclude_hosts: a Source drops the Observations whose name matches, and hh sync
# reports how many ("N excluded"). Regenerate with `make demos`.
Output docs/assets/demos/exclude_hosts.gif
Source scripts/demo/settings.tape
Set Height 620
Source scripts/demo/prelude.tape

# Hidden: a config whose chef Source excludes the two stage web Hosts, and a
# private Cache, so the changed Scope does not leak into the other demos.
Hide
Type `sed 's/^type = "chef"/&\nexclude_hosts = ["^web-0[45]"]/' $HH_CONFIG > $HOME/excluding.toml`
Enter
Type "cp -r $XDG_CACHE_HOME $HOME/cache-excluding; export XDG_CACHE_HOME=$HOME/cache-excluding"
Enter
Type "clear"
Enter
Show

Type "head -4 $HOME/excluding.toml"
Sleep 750ms
Enter
Sleep 3750ms
Type "hh --config $HOME/excluding.toml sync"
Sleep 750ms
Enter
Sleep 4500ms
Type "hh --config $HOME/excluding.toml search web-04"
Sleep 750ms
Enter
Sleep 4500ms
