#!/bin/sh
# Runs inside garam's Linux, from the test's disk, as root: waits for this commit's daemon, which the
# system runs from the image of garam's programs, and runs the host sandbox's tests as the account that
# runs the bots. The system itself carries none of this. The console says GARAM-TEST PASS or FAIL.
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

# What the PC will tell (ADR-0477 decisions 24, 25 and 32), told again while the test runs.
tell() {
	while :; do
		# "until" is an uptime 25 s from now, and "wall" the wall clock's reading then.
		# python3-minimal has the time module and no json.
		times=$(python3 -I -c 'import time; print(time.clock_gettime(time.CLOCK_BOOTTIME) + 25, time.time() + 25)')
		told="\"until\":${times% *},\"wall\":${times#* }"
		printf '{%s,"networks":["192.168.0.4/24"]}\n' "$told" >/run/garam-pc/.addresses
		printf '{%s,"total":17179869184,"available":8589934592}\n' "$told" >/run/garam-pc/.memory
		printf '{%s,"free":68719476736}\n' "$told" >/run/garam-pc/.disk
		chown garam:garam /run/garam-pc/.addresses /run/garam-pc/.memory /run/garam-pc/.disk
		mv /run/garam-pc/.addresses /run/garam-pc/pc-addresses
		mv /run/garam-pc/.memory /run/garam-pc/pc-memory
		mv /run/garam-pc/.disk /run/garam-pc/pc-disk
		sleep 5
	done
}
systemd-tmpfiles --create /usr/lib/tmpfiles.d/garam-linux.conf || fail 'no folder for what the PC tells'
tell &

systemctl --no-block start multi-user.target
# An emulated machine takes many times as long as one on KVM.
limit=90
test ! -e $test_disk/boot-only || limit=600
tries=0
until curl -s -o /dev/null --max-time 2 --unix-socket /run/user/$uid/garam-bot/api.sock http://garam/; do
	tries=$((tries + 1))
	if [ "$tries" -ge "$limit" ]; then
		as_garam systemctl --user status --no-pager garam-bot-daemon.service
		journalctl -b --no-pager -n 40 _SYSTEMD_USER_UNIT=garam-bot-daemon.service
		fail 'the daemon does not answer'
	fi
	sleep 1
done
say "the daemon answers, $(cut -d ' ' -f 1 /proc/uptime) s after the kernel began"

# What the system promises of itself.
test "$(findmnt -n -o FSTYPE /)" = squashfs || fail 'the system is not the read-only one'
test "$(findmnt -n -o SOURCE /)" = /dev/mapper/system || fail 'the system is not the verified one'
# Its name is garam's, and what tools read of it says Debian 13
# (ADR-0511).
for line in "NAME=\"garam's Linux\"" "PRETTY_NAME=\"garam's Linux\"" ID=debian 'VERSION_ID="13"'; do
	grep -qxF "$line" /etc/os-release || fail "/etc/os-release does not say $line"
done
for file in /etc/issue /etc/issue.net /etc/motd; do
	grep -q "garam's Linux" "$file" && ! grep -q 'Debian GNU' "$file" || fail "$file does not name garam's Linux"
done
test "$(grep -c 'signed-by=/usr/share/keyrings/debian-archive-keyring.pgp' /etc/apt/sources.list)" = 3 ||
	fail "apt's sources are not held to the system's keyring: $(cat /etc/apt/sources.list)"
# The kernel settings, which Debian's kernel and packages do not all set
# by themselves.
for setting in kernel.kptr_restrict=1 kernel.yama.ptrace_scope=1 vm.mmap_min_addr=65536 \
	fs.protected_symlinks=1 fs.protected_hardlinks=1 fs.protected_fifos=1 fs.protected_regular=2; do
	test "$(sysctl -n "${setting%=*}")" = "${setting#*=}" ||
		fail "${setting%=*} is $(sysctl -n "${setting%=*}"), not ${setting#*=}"
done
grep -q '^garam-bwrap ' /sys/kernel/security/apparmor/profiles || fail "the profile of garam's bubblewrap is not loaded"
# Neither disk has a feature the form does not have.
for disk in /dev/disk/by-id/virtio-garam-work /dev/mapper/garam-logins; do
	features=$(dumpe2fs -h "$disk" 2>/dev/null | sed -n 's/^Filesystem features: *//p')
	case " $features " in *' extent '*) ;; *) fail "the features of $disk are not read: $features" ;; esac
	case " $features " in *' orphan_file '* | *' metadata_csum_seed '*) fail "$disk was made with $features" ;; esac
done
# garam's programs are the verified image's, mounted read-only with no setuid and no device, and the
# daemon that answers is the one in it.
programs=/usr/lib/garam/programs
test "$(findmnt -n -o SOURCE,FSTYPE $programs | tr -s ' ')" = '/dev/mapper/programs squashfs' ||
	fail "garam's programs are not the verified ones"
options=,$(findmnt -n -o OPTIONS $programs),
for option in ro nosuid nodev; do
	case $options in *",$option,"*) ;; *) fail "garam's programs are mounted without $option" ;; esac
done
test -z "$(find $programs -perm /6000)" || fail "a program of garam's is setuid or setgid"
daemon=$(as_garam systemctl --user show -p MainPID --value garam-bot-daemon.service)
test "$(readlink "/proc/$daemon/exe")" = $programs/garam-bot || fail 'the daemon is not that of the image'
# No engine is in this system, so the daemon of a Mac is told where to fetch them, and serves the
# engines there are (ADR-0502).
tr '\0' '\n' </proc/$daemon/cmdline | grep -qx -- --engines-dir=/home/garam/.local/state/garam-bot/engines ||
	fail 'the daemon was given no folder for the engines'
engines=$(as_garam curl -sf --unix-socket /run/user/$uid/garam-bot/api.sock http://daemon/daemon/v1alpha1/engines) ||
	fail 'the daemon serves no engines'
case $engines in *'"claude-code"'*) ;; *) fail 'the daemon names no engine to fetch' ;; esac
for program in claude-adapter acp-adapter sluice garam-linux-bridge; do
	test -x "$programs/$program" || fail "the image holds no $program"
done
test "$(readlink -f /usr/lib/garam/garam-linux-bridge)" = $programs/garam-linux-bridge ||
	fail 'the unit of the bridge does not name that of the image'
# A deleted chat leaves opencode's database with it, which the daemon asks of the system.
as_garam sqlite3 -version >/dev/null || fail 'the system has no sqlite3'
for folder in /home/garam /home/garam/.local/state/garam-bot/logins; do
	test "$(findmnt -n -o FSTYPE "$folder")" = ext4 || fail "$folder is not on a disk of its own"
	test "$(cat "$folder/.garam-data")" = 1 || fail "$folder does not say its form"
done
test "$(findmnt -n -o SOURCE /home/garam)" != "$(findmnt -n -o SOURCE /home/garam/.local/state/garam-bot/logins)" ||
	fail 'the work and the logins are one disk'

# The logins are encrypted on their disk, and nothing takes a key any more.
logins=/home/garam/.local/state/garam-bot/logins
test "$(findmnt -n -o SOURCE $logins)" = /dev/mapper/garam-logins || fail 'the logins are not on the opened disk'
test "$(blkid -p -o value -s TYPE /dev/disk/by-id/virtio-garam-logins)" = crypto_LUKS || fail 'the disk of the logins is not encrypted'
ss --vsock --listening --numeric | grep ':478 ' && fail 'port 478 is open'
# The second start on the same disk is for this alone.
case " $(cat /proc/cmdline) " in
*' garam.test=again '*)
	test "$(cat $logins/first)" = kept || fail 'the logins of the first start are gone'
	say 'the logins of the first start are there'
	say PASS
	exit 0
	;;
esac
echo kept >$logins/first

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

# What the PC tells reaches the daemon's unit and a runner's, and what it
# tells of its disk the daemon's alone.
for unit in garam-bot-daemon.service garam-bot-runner@test.service; do
	told=$(as_garam systemctl --user show -p Environment --value "$unit")
	for variable in GARAM_PC_ADDRESSES=/run/garam-pc/pc-addresses GARAM_PC_MEMORY=/run/garam-pc/pc-memory; do
		case " $told " in *" $variable "*) ;; *) fail "$unit lacks $variable" ;; esac
	done
done
told=$(as_garam systemctl --user show -p Environment --value garam-bot-daemon.service)
case " $told " in *" GARAM_PC_DISK=/run/garam-pc/pc-disk "*) ;; *) fail "the daemon lacks GARAM_PC_DISK" ;; esac
# The user manager lets a unit of its own end in the time that unit has, and is not ended before it.
manager=$(systemctl show -p TimeoutStopUSec --value user@1000.service)
for unit in garam-bot-daemon.service garam-bot-runner@test.service; do
	limit=$(as_garam systemctl --user show -p TimeoutStopUSec --value "$unit")
	test "$(systemd-analyze timespan "$manager" | sed -n 's/.*μs: //p')" -gt "$(systemd-analyze timespan "$limit" | sed -n 's/.*μs: //p')" ||
		fail "$unit may take $limit to stop, and its manager $manager: $(systemctl show -p DropInPaths --value user@1000.service)"
done
say 'the bridge and the units are as the system says'

# The gateway is the account's manager's, from the image, and its control socket, at the folder the
# bridge and the daemon name, answers. It starts again however it ends.
gateway=/run/garam-egress
patience=90
test ! -e $test_disk/boot-only || patience=600
egress() { as_garam systemctl --user show -p "$1" --value garam-egress.service; }
answers() {
	tries=0
	until curl -s -f -o /dev/null --max-time 2 --unix-socket $gateway/sock/control http://sluice/v1/health; do
		tries=$((tries + 1))
		if [ "$tries" -ge "$patience" ]; then
			journalctl -b --no-pager -n 40 _SYSTEMD_USER_UNIT=garam-egress.service
			fail "the egress gateway $1"
		fi
		sleep 1
	done
}
answers 'does not answer'
for folder in $gateway $gateway/sock; do
	test "$(stat -c '%U %a' "$folder")" = 'garam 700' || fail "$folder is open to others"
done
# Whether the command names a process again, and another than $pid. One reading of it answers both: a
# unit whose process has just ended names the old one, and a moment later none.
replaced() { now=$("$@") && test "$now" != 0 && test "$now" != "$pid"; }
pid=$(egress MainPID)
test "$(readlink "/proc/$pid/exe")" = $programs/sluice || fail 'the gateway is not that of the image'
# The manager holds the loaded unit to what no later line has loosened.
test "$(egress NoNewPrivileges)" = yes || fail 'the gateway may gain privileges'
# What starts no sandbox makes no namespace (ADR-0511 decision 5).
test "$(egress RestrictNamespaces)" = yes || fail 'the gateway may make namespaces'
test "$(systemctl show -p RestrictNamespaces --value garam-linux-bridge.service)" = yes ||
	fail 'the bridge may make namespaces'
families=$(egress RestrictAddressFamilies | tr ' ' '\n' | sort | tr '\n' ' ')
test "$families" = 'AF_INET AF_INET6 AF_NETLINK AF_UNIX ' || fail "the gateway's address families: $families"
calls=" $(egress SystemCallFilter) "
case $calls in *' read '*) ;; *) fail "the gateway's system calls are not a list of those allowed: $calls" ;; esac
for call in mount io_uring_setup io_uring_enter io_uring_register; do
	case $calls in *" $call "*) fail "the gateway may call $call" ;; esac
done
tr '\0' '\n' <"/proc/$daemon/cmdline" | grep -qx -- "--egress-gateway-dir=$gateway" ||
	fail 'the daemon does not name the folder of the gateway'
kill -9 "$pid"
tries=0
until replaced egress MainPID; do
	tries=$((tries + 1))
	test "$tries" -lt "$patience" || fail 'the egress gateway is not started again'
	sleep 1
done
answers 'does not answer once started again'
say 'the egress gateway runs, and is started again'
# What follows is timed, and tries the daemon's sandbox, which is not of the architecture: the system
# booted on KVM holds it to that.
if [ -e $test_disk/boot-only ]; then
	say PASS
	exit 0
fi

# A clock that stood still, as while the PC slept, is set to the machine's own, which goes on.
# What sets it may do nothing else, and goes on however often it failed.
clock() { systemctl show -p MainPID --value garam-clock.service; }
# within <tries> <condition> <what>: waits a tenth of a second for each try.
within() {
	tries=0
	until eval "$2"; do
		tries=$((tries + 1))
		test "$tries" -lt "$1" || fail "$3"
		sleep 0.1
	done
}
for _ in 1 2 3 4 5 6; do
	pid=$(clock)
	test "$pid" != 0 && kill "$pid" || fail 'the clock is not kept'
	within 50 'replaced clock' 'the clock is kept no more after its keeper failed'
done
within 50 'test "$(cat "/proc/$(clock)/comm")" = clock.sh' 'the keeper of the clock does not run'
status=/proc/$(clock)/status
test "$(awk '$1 ~ /^Cap(Inh|Prm|Eff|Bnd|Amb):/ { print $2 }' "$status" | sort -u)" = 0000000002000000 ||
	fail 'the keeper of the clock may do more than set it'
test "$(awk '$1 == "Uid:" { print $2 }' "$status")" -ge 61184 || fail 'the keeper of the clock has an account of the system'
for ago in '1 hour ago' '1 hour'; do
	date -s "$ago" >/dev/null
	within 100 'apart=$(($(cat /sys/class/rtc/rtc0/since_epoch) - $(date +%s))) && test "$apart" -le 2 && test "$apart" -ge -2' \
		"the clock is set to $ago and is not set back"
done
say 'the clock follows the PC'

# Names are asked of the servers the network tells, by the file and not through resolved: a lost
# question is asked again in a second, and a server that changed is followed.
# A file of the test's, read before the system's, in which the network is what QEMU's is and tells the
# one name server given.
override=/run/systemd/network/05-test.network
mkdir -p /run/systemd/network
# tells <server>: has the network's name server be that one.
tells() {
	printf '[Match]\nName=en* eth*\n[Network]\nAddress=10.0.2.15/24\nGateway=10.0.2.2\nDNS=%s\n' "$1" >$override
	networkctl reload
	tries=0
	until test "$(grep '^nameserver' /etc/resolv.conf | sort -u)" = "nameserver $1"; do
		tries=$((tries + 1))
		test "$tries" -lt 100 || fail "/etc/resolv.conf does not follow the server $1: $(cat /etc/resolv.conf)"
		sleep 0.2
	done
	grep -qx 'options timeout:1 attempts:5' /etc/resolv.conf || fail 'a lost question is not asked again in a second'
}
python3 -I $test_disk/names.py 127.0.0.2 192.0.2.1 &
one=$!
python3 -I $test_disk/names.py 127.0.0.3 192.0.2.2 &
two=$!
# A port that nothing listens at yet refuses at once, which is not the loss this is about.
tries=0
until test "$(ss -H -lun 'sport = :53' | grep -c -E '127\.0\.0\.[23]:53')" = 2; do
	tries=$((tries + 1))
	test "$tries" -lt 100 || fail 'the test has no name servers'
	sleep 0.1
done
for answered in '127.0.0.2 192.0.2.1' '127.0.0.3 192.0.2.2'; do
	tells "${answered% *}"
	began=$(date +%s%3N)
	address=$(getent ahostsv4 garam.test | awk 'NR == 1 { print $1 }')
	took=$(($(date +%s%3N) - began))
	test "$address" = "${answered#* }" || fail "the server ${answered% *} was not asked: '$address'"
	test "$took" -lt 2000 || fail "a name whose first question was lost took $took ms"
done
/usr/lib/garam/resolv.sh /dev/null
grep -qx 'nameserver 127.0.0.3' /etc/resolv.conf || fail 'a network with no server yet took the file of before'
kill $one $two
rm $override
networkctl reload
say 'names are asked again in a second, and of the server in use'

# Told in full, and counted: a run in which every test skipped would otherwise read as one that passed.
report=/tmp/garam-tests
# The tests start units of their own, which get the manager's PATH: theirs is to find the copy of
# bubblewrap that AppArmor lets make a user namespace, as the daemon's flag does.
as_garam systemctl --user set-environment PATH=/usr/lib/garam:/usr/bin:/bin || fail 'the manager takes no PATH'
as_garam systemd-run --user --pipe --quiet -p Delegate=yes -p "WorkingDirectory=$test_disk/pkg/hostworkspace" \
	env PATH=/usr/lib/garam:/usr/bin:/bin GARAM_BOT_REQUIRE_USERNS=1 GARAM_BOT_REQUIRE_CGROUPS=1 \
	"HOSTWORKSPACE_TEST_IMAGE=$test_disk/image" \
	"$test_disk/hostworkspace.test" -test.skip='Browser|TestEngines' -test.timeout=15m -test.v >$report 2>&1
code=$?
passed=$(grep -c -E '^ *--- PASS:' $report)
say "tests of the host sandbox: $passed passed, $(grep -c -E '^ *--- FAIL:' $report) failed, $(grep -c -E '^ *--- SKIP:' $report) skipped, without the browser's and the engines'"
grep -E '^ *--- SKIP:' $report
if [ "$code" != 0 ] || [ "$passed" = 0 ]; then
	cat $report
	fail 'the tests of the host sandbox'
fi
# With the gateway killed and stopped, what it served for a Bot is reached no other way. The test
# gives the running gateway a table first, and leaves the unit stopped.
stopped=/tmp/garam-stopped-gateway
as_garam env GARAM_BOT_STOPPED_GATEWAY=$gateway "$test_disk/hostworkspace.test" \
	-test.run='^TestEgressProxy_GoesNoOtherWayWhileTheSystemsGatewayIsStopped$' -test.v >$stopped 2>&1
code=$?
if [ "$code" != 0 ] || ! grep -q '^--- PASS:' $stopped; then
	cat $stopped
	fail 'a bot goes out past a stopped egress gateway'
fi
as_garam systemctl --user start garam-egress.service || fail 'the egress gateway is not started'
say 'with the egress gateway killed and stopped, what it served is not reached'

# With no app for two minutes the bridge has the gateway start again, which holds nothing then. None
# is there in this test, so the bridge ends it two minutes after it started.
pid=$(egress MainPID)
systemctl start garam-linux-bridge.service || fail 'the bridge does not start'
tries=0
until replaced egress MainPID; do
	tries=$((tries + 1))
	test "$tries" -lt 180 || {
		journalctl -b --no-pager -n 20 -u garam-linux-bridge.service
		fail 'the bridge does not end the gateway that no app holds'
	}
	sleep 1
done
answers 'does not answer once the bridge ended it'
say 'with no app, the bridge has the gateway start again'
sh $test_disk/refusals.sh || fail 'what garam-data refuses'
say PASS
