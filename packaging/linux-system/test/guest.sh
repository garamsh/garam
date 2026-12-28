#!/bin/sh
# Runs inside garam's Linux, from the test's disk, as root: lays this commit's daemon over the system,
# waits for it to answer, and runs the host sandbox's tests as the account that runs the bots. The
# system itself carries none of this. The console says GARAM-TEST PASS or FAIL.
exec >/dev/console 2>&1
test_disk=/mnt
uid=1000

say() { echo "GARAM-TEST $*"; }
fail() {
	say "FAIL $*"
	journalctl -b --no-pager -p warning | tail -n 60
	exit 1
}
as_garam() { runuser -u garam -- env XDG_RUNTIME_DIR=/run/user/$uid "$@"; }

# The daemon is where its unit names it, as the program that will start it there will be.
mount -t overlay overlay -o "lowerdir=$test_disk/bin:/usr/bin" /usr/bin || fail 'no overlay'

# What the PC will tell (ADR-0477 decisions 24, 25 and 32), told again while the test runs.
tell() {
	while :; do
		now=$(cut -d . -f 1 /proc/uptime)
		printf '{"until":%s,"networks":["192.168.0.4/24"]}\n' $((now + 25)) >/run/garam-pc/.addresses
		printf '{"until":%s,"total":17179869184,"available":8589934592}\n' $((now + 25)) >/run/garam-pc/.memory
		chown garam:garam /run/garam-pc/.addresses /run/garam-pc/.memory
		mv /run/garam-pc/.addresses /run/garam-pc/pc-addresses
		mv /run/garam-pc/.memory /run/garam-pc/pc-memory
		sleep 5
	done
}
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-linux.conf || fail 'no folder for what the PC tells'
tell &

systemctl --no-block start multi-user.target
tries=0
until curl -s -o /dev/null --max-time 2 --unix-socket /run/user/$uid/garam-bot/api.sock http://garam/; do
	tries=$((tries + 1))
	if [ "$tries" -ge 90 ]; then
		as_garam systemctl --user status --no-pager garam-bot-daemon.service
		fail 'the daemon does not answer'
	fi
	sleep 1
done
say "the daemon answers, $(cut -d ' ' -f 1 /proc/uptime) s after the kernel began"

# What the system promises of itself.
test "$(findmnt -n -o FSTYPE /)" = squashfs || fail 'the system is not the read-only one'
test "$(findmnt -n -o SOURCE /)" = /dev/mapper/system || fail 'the system is not the verified one'
for folder in /home/garam /home/garam/.local/state/garam-bot/logins; do
	test "$(findmnt -n -o FSTYPE "$folder")" = ext4 || fail "$folder is not on a disk of its own"
	test "$(cat "$folder/.garam-data")" = 1 || fail "$folder does not say its form"
done
test "$(findmnt -n -o SOURCE /home/garam)" != "$(findmnt -n -o SOURCE /home/garam/.local/state/garam-bot/logins)" ||
	fail 'the work and the logins are one disk'

# The bridge's port is the system manager's, and the account that runs the bots cannot open it.
systemctl is-active --quiet garam-linux-bridge.socket || fail 'the bridge has no socket'
ss --vsock --listening --processes --numeric | grep -E ':477 .*\(\("systemd",pid=1,' >/dev/null ||
	fail 'port 477 is not held by the system manager'
refusal=$(runuser -u garam -- python3 -c '
import errno, socket
try:
    socket.socket(socket.AF_VSOCK, socket.SOCK_STREAM).bind((socket.VMADDR_CID_ANY, 477))
    print("bound")
except OSError as e:
    print(errno.errorcode[e.errno])
')
test "$refusal" = EACCES || fail "the account that runs the bots and port 477: $refusal"

# What the PC tells reaches the daemon's unit and a runner's.
for unit in garam-bot-daemon.service garam-bot-runner@test.service; do
	told=$(as_garam systemctl --user show -p Environment --value "$unit")
	for variable in GARAM_PC_ADDRESSES=/run/garam-pc/pc-addresses GARAM_PC_MEMORY=/run/garam-pc/pc-memory; do
		case " $told " in *" $variable "*) ;; *) fail "$unit lacks $variable" ;; esac
	done
done
say 'the bridge and the units are as the system says'

# Told in full, and counted: a run in which every test skipped would otherwise read as one that passed.
report=/tmp/garam-tests
as_garam systemd-run --user --pipe --quiet -p Delegate=yes -p "WorkingDirectory=$test_disk/pkg/hostworkspace" \
	env PATH=/usr/lib/garam:/usr/bin:/bin GARAM_BOT_REQUIRE_USERNS=1 GARAM_BOT_REQUIRE_CGROUPS=1 \
	"HOSTWORKSPACE_TEST_IMAGE=$test_disk/image" \
	"$test_disk/hostworkspace.test" -test.skip='Browser|TestEngines' -test.timeout=15m -test.v >$report 2>&1
code=$?
passed=$(grep -c -E '^ *--- PASS:' $report)
say "tests of the host sandbox: $passed passed, $(grep -c -E '^ *--- FAIL:' $report) failed, $(grep -c -E '^ *--- SKIP:' $report) skipped, without the browser's and the engines'"
grep -E -A20 '^ *--- (FAIL|SKIP):|^panic:' $report | head -n 300
test "$code" = 0 && test "$passed" -gt 0 || fail 'the tests of the host sandbox'
say PASS
