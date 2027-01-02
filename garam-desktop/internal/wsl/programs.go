package wsl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// ErrPrograms is a distribution that does not hold the image of garam's
// programs that was asked for, whole. The app puts it in again.
var ErrPrograms = errors.New("the distribution does not hold this image of garam's programs")

const (
	// programsFolder is root's alone, in the distribution.
	programsFolder = "/var/lib/garam-programs"
	// programsMount is where the units find garam's programs.
	programsMount = "/usr/lib/garam/programs"
	// differs is the exit of a script that found no such image.
	differs = 3
	// systemPath keeps a script to the system's programs, whatever the PC hands in.
	systemPath = "PATH=/usr/sbin:/usr/bin:/sbin:/bin; "
	// startLimit is how long a start waits for the distribution.
	startLimit = 2 * time.Minute
	// alone has one script at a time keep or mount the images: its lock
	// goes with the shell, however that ends.
	alone = "exec 9>/run/garam-programs.lock; flock 9; "
	// mounted is the file behind what is mounted on top.
	mounted = "$(losetup -n -O BACK-FILE $(findmnt -n -o SOURCE --mountpoint " + programsMount + " | tail -n 1))"
)

var sha256Form = regexp.MustCompile(`^[0-9a-f]{64}$`)

// asRoot runs script in name as root, with the system's own programs and no
// other. The script holds no quotation mark, which wsl.exe would read for
// itself.
func (d Distributions) asRoot(ctx context.Context, name, script string, stdin io.Reader) error {
	_, err := d.WSL.Run(ctx, stdin, "--distribution", name, "--user", "root", "--exec", "/bin/sh", "-c", systemPath+script)
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && exit.ExitCode() == differs {
		return fmt.Errorf("%w: %w", ErrPrograms, err)
	}
	return err
}

// keeper answers an error where sum is no SHA-256, or name is none of
// garam's.
func (d Distributions) keeper(ctx context.Context, name, sum string) error {
	if !sha256Form.MatchString(sum) {
		return fmt.Errorf("%q is no SHA-256", sum)
	}
	return d.mine(ctx, name)
}

// mine answers an error where name is none of garam's.
func (d Distributions) mine(ctx context.Context, name string) error {
	if !d.ours(name) {
		return fmt.Errorf("%w: %s", ErrNotOurs, name)
	}
	id, err := d.folder()
	if err != nil {
		return err
	}
	ok, err := d.made(ctx, name, id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotOurs, name)
	}
	return nil
}

// PutPrograms has name keep image, whose SHA-256 is sum, as the caller
// checked it against the signed list (ADR-0507). The images whose sums are
// in keep stay beside it, as does the one that is mounted, and every other
// goes.
func (d Distributions) PutPrograms(ctx context.Context, name string, image io.Reader, sum string, keep ...string) error {
	for _, other := range keep {
		if !sha256Form.MatchString(other) {
			return fmt.Errorf("%q is no SHA-256", other)
		}
	}
	if err := d.keeper(ctx, name, sum); err != nil {
		return err
	}
	kept := "*/" + sum + ".img"
	for _, other := range keep {
		kept += "|*/" + other + ".img"
	}
	at := programsFolder + "/" + sum
	script := "set -eu; umask 077; " + alone +
		"mkdir -p " + programsFolder + "; rm -f " + programsFolder + "/*.new; " +
		// What did not come whole takes no room of the disk.
		"trap 'rm -f " + at + ".new' EXIT; trap 'exit 1' HUP INT TERM; " +
		"cat >" + at + ".new; " +
		"test $(sha256sum " + at + ".new | cut -c 1-64) = " + sum + " || exit 3; " +
		"sync " + at + ".new; mv " + at + ".new " + at + ".img; sync " + programsFolder + "; " +
		"used=; if mountpoint -q " + programsMount + "; then used=" + mounted + "; fi; " +
		"for f in " + programsFolder + "/*.img; do case $f in " + kept + "|$used) ;; *) rm -f $f ;; esac; done"
	ctx, cancel := context.WithTimeout(ctx, programsLimit)
	defer cancel()
	if err := d.asRoot(ctx, name, script, image); err != nil {
		return fmt.Errorf("put garam's programs in %s: %w", name, err)
	}
	return nil
}

// AttachPrograms mounts the image of sum that name keeps, read-only, once
// root there finds it whole. What it hashes is the read-only device that it
// then mounts, so that no other file takes its place between.
//
// It is the gate of each start of the distribution: one run of one shell
// reads the walls and then mounts, and the mount goes when the distribution
// stops, without which nothing of garam's starts. Where the walls do not
// read as closed, or were not read, it answers [ErrOpen]. It does nothing
// where that image is what is mounted already.
func (d Distributions) AttachPrograms(ctx context.Context, name, sum string) error {
	if err := d.keeper(ctx, name, sum); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	file := programsFolder + "/" + sum + ".img"
	script := "set -eu; " + walls + alone +
		"if mountpoint -q " + programsMount + "; then " +
		"case " + mounted + " in " + file + ") exit 0 ;; esac; " +
		"while mountpoint -q " + programsMount + "; do umount " + programsMount + "; done; fi; " +
		// A device that a run which was ended left goes: none is mounted.
		"losetup -n -O NAME,BACK-FILE | while read -r d f; do " +
		"case $f in " + programsFolder + "/*) losetup -d $d ;; esac; done; " +
		"test -f " + file + " && test ! -L " + file + " || exit 3; " +
		"dev=$(losetup --find --show --read-only " + file + "); " +
		// The device goes with the shell, or else with the mount.
		"trap 'losetup -d $dev' EXIT; trap 'exit 1' HUP INT TERM; " +
		"test $(sha256sum $dev | cut -c 1-64) = " + sum + " || exit 3; " +
		"mount -t squashfs -o ro,nosuid,nodev $dev " + programsMount
	if err := d.asRoot(ctx, name, script, nil); err != nil {
		if !read(err) {
			err = fmt.Errorf("%w: %w", ErrOpen, err)
		}
		return fmt.Errorf("mount garam's programs in %s: %w", name, err)
	}
	return nil
}

// read says whether the script that failed with err had found the walls
// closed before it did.
func read(err error) bool {
	var said *Error
	return errors.As(err, &said) && strings.Contains(said.Said, closed)
}
