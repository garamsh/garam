#!/bin/sh
# What a VM says of itself once a scene failed.
. ./session.sh
for unit in garam-bot-daemon 'garam-bot-runner@*' 'garam-egress@*'; do
	echo "== $unit"
	journalctl --user -u "$unit" -o cat --no-pager | tail -n 60
done
echo '== the app'
tail -n 80 ~/app.log
echo '== the launcher'
/usr/lib/garam/garam-launch state
echo '== the window'
pc window
echo '== denied'
sudo journalctl -k --no-pager | grep -iE 'denied' | grep -v '"who"' | tail -n 20
