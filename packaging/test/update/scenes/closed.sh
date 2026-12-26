# shellcheck shell=sh
# Whatever ends the bots leaves no process of a sandbox.
on "first $v1; pc signed-in"
busy="pc daemon; pc ask words m\$(date +%s) 'work 900'; pc ask tools m\$(date +%s) 'use a tool, work 900'"
on "$busy; systemctl --user stop garam-bot-daemon; pc none-left"
# systemd 255 answers that a kill failed where a process ends meanwhile.
# What came of it is what is looked at.
on "systemctl --user start garam-bot-daemon; $busy; systemctl --user kill -s KILL 'garam-bot-runner@*' || true; systemctl --user stop garam-bot-daemon garam-bots.slice; pc none-left"
on "systemctl --user start garam-bot-daemon; $busy; systemctl --user stop garam-bot-daemon garam-bots.slice; pc none-left"
on "systemctl --user start garam-bot-daemon; $busy; unpackage; pc none-left"
