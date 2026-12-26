# shellcheck shell=sh
# A version on trial is not undone by a person who signs out or a PC
# that goes off, twice each, with the app open and a bot at work.
on "first $v1; pc signed-in; pc open; pc released $v2; pc offered $v2; pc press Update; pc runs $v2"
goes_on() { on "signed_in; pc daemon; pc open; pc runs $v2; pc undone-none"; }
on "pc ask words cut 'work 200'"
for _ in 1 2; do
	on "pc at-work words cut"
	in_vm 'sudo systemctl restart user@$(id -u)'
	goes_on
done
for _ in 1 2; do
	on "pc at-work words cut"
	in_vm 'sudo systemctl reboot' || true
	sleep 5
	answers
	goes_on
done
# What was cut each time is done again from its start, to its end.
on "pc answered words cut word 200"
