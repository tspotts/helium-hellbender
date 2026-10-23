# address_preference: what Connect ssh's to. By default an FQDN beats an IP;
# --address-preference ansible_host puts the inventory's address first. The
# query matches three Hosts, so the Picker opens and Enter connects to the
# first. The fake ssh prints its target. Regenerate with `make demos`.
Output docs/assets/demos/address_preference.gif
Source scripts/demo/settings.tape
Source scripts/demo/prelude.tape

Type "hh web-01.prod"
Sleep 1100ms
Enter
Sleep 3400ms
Enter
Sleep 5600ms

Type "hh --address-preference ansible_host web-01.prod"
Sleep 1100ms
Enter
Sleep 3400ms
Enter
Sleep 5600ms
