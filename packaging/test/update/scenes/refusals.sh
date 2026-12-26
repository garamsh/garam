# shellcheck shell=sh
# What root's helper installs: no package that another key signed, that
# is not above the installed one, of another name, or that was changed.
on "first $v2"
refuses() {
	on "python3 handed.py $1 >handed; if sudo /usr/lib/garam/garam-install install <handed 2>said; then exit 1; fi; cat said; grep -q '$2' said"
	on "test \"\$(pc installed)\" = $v2"
}
refuses "dist/$v1" 'is not newer than'
refuses "--key dist/stranger.sec.asc dist/$v4" 'sign'
refuses "--changed dist/$v4" 'not'
on "sudo mkdir -p /usr/share/garam; ! /usr/lib/garam/garam-install install <handed"
on "python3 handed.py dist/$v4 | sudo /usr/lib/garam/garam-install install; test \"\$(pc installed)\" = $v4"

# What the app itself takes nothing of: a changed archive, a disk with
# too little room, and a home that no program may run from.
folder='.local/share/garam/versions'
disk() { on "cd ~; pc close; sudo umount $folder 2>/dev/null || true; mkdir -p $folder; truncate -s $1 disk; /usr/sbin/mkfs.ext4 -q -F disk; sudo mount -o loop,$2 disk $folder; sudo chown tester: $folder; chmod 700 $folder; pc open; pc looks"; }
on "package $v1; pc daemon; cp dist/$v2/garam-$v2-linux-amd64.tar.gz whole; printf x >>dist/$v2/garam-$v2-linux-amd64.tar.gz"
on "pc released $v2; pc open; pc looks; pc see 'is not what garam released'; test -z \"\$(pc versions)\""
on "mv whole dist/$v2/garam-$v2-linux-amd64.tar.gz"
disk 200M rw
on "pc see 'enough free space on the disk'; pc runs $v1"
disk 3G noexec
on "pc see 'let programs run from your home folder'; pc runs $v1"
