# shellcheck shell=sh
# What a person drags in the window with the mouse goes where it is let
# go, and nothing else is lost or doubled: on X11, and on Wayland, whose
# compositors end a drag each in their own way.
on "first $v1; pc open; python3 ./drag.py"
test "$distro" != arch || {
	on 'at_the_screen wayland'
	for compositor in labwc cosmic-comp; do
		on "pc close; rm -r ~/.local/share/garam/desktop; on_wayland $compositor; pc open; python3 ./drag.py"
	done
}
