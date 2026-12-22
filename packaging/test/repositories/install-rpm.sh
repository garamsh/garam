#!/bin/sh
# Registers the dnf repository as the download page says, with file
# addresses, installs from it, takes the next releases by a system
# upgrade and installs an earlier one again, with both signature checks
# on. /first and /last are the storage after publish.sh's first and last
# releases. Changes the machine it runs on.
set -eu

ln -s /first /repo
sed 's|http://127.0.0.1:8000|file:///repo|' /first/garam/rpm/garam.repo >/etc/yum.repos.d/garam.repo
grep -qx 'repo_gpgcheck=1' /etc/yum.repos.d/garam.repo
dnf() { command dnf -y --disablerepo='*' --enablerepo=garam --refresh "$@"; }
installed() {
	test "$(rpm -q --qf '%{VERSION}' garam)" = "$1" || {
		echo "install test: dnf has $(rpm -q garam), want $1" >&2
		exit 1
	}
}
dnf install garam
installed '0.1.0~dev.1'

ln -sfn /last /repo
dnf upgrade
installed '0.1.0~rc.1'

dnf downgrade 'garam-0.1.0~dev.1'
installed '0.1.0~dev.1'
# Where the app reads that a person switched the repository off.
command dnf config-manager setopt garam.enabled=0
grep -qx 'enabled=0' /etc/dnf/repos.override.d/99-config_manager.repo
echo 'repositories test: dnf passed'
