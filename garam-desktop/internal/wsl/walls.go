package wsl

import "errors"

// ErrOpen is a Linux that does not read as closed off from the PC as garam's
// is, in which no bot starts: open, or not read at all.
var ErrOpen = errors.New("garam's Linux is not closed off from the PC")

// closed is what a script says once it found the PC kept out.
const closed = "garam: the walls are closed"

// walls checks, as root, what each start has checked before a bot
// (ADR-0477 decision 13), in the shell that then mounts the programs: the
// account, that Windows programs are off, which kernel runs by its name,
// and that nothing is mounted but what garam's Linux has under WSL 2. WSL
// gives a process the address of its way to Windows programs only where
// they are on. The script holds no quotation mark, which wsl.exe would
// read for itself.
const walls = `shut() { echo open: $* >&2; exit 4; }; ` +
	`case $(id -u garam) in 1000) ;; *) shut the account of bots is not a plain one ;; esac; ` +
	`case $(id -G garam) in 1000) ;; *) shut the account of bots is in another group ;; esac; ` +
	`case $(uname -r) in *-microsoft-standard-WSL2*) ;; *) shut the kernel is not named as that of WSL 2 ;; esac; ` +
	`case x${WSL_INTEROP:-} in x) ;; *) shut Windows programs are on ;; esac; ` +
	`top=; while read -r from at type rest; do case $type:$at in ` +
	`ext4:/) top=1 ;; ` +
	`proc:*|sysfs:*|devtmpfs:*|devpts:*|tmpfs:*|binfmt_misc:*|cgroup2:*|mqueue:*|tracefs:*|debugfs:*|hugetlbfs:*|fusectl:*|configfs:*) ;; ` +
	`rootfs:/init|ext4:/mnt/wslg/distro|ext4:/usr/src/linux-headers-*) ;; ` +
	`overlay:/usr/lib/modules/*|overlay:/mnt/wslg/versions.txt|overlay:/mnt/wslg/doc) ;; ` +
	`squashfs:` + programsMount + `) ;; ` +
	`*) shut $type is mounted at $at ;; esac; done </proc/1/mounts; ` +
	`case x$top in x1) ;; *) shut the mounts could not be read ;; esac; ` +
	`echo ` + closed + `; `
