# Sourced by sign.sh and staple.sh.

# mask keeps the names a Developer ID certificate carries out of the log
# of a public repository.
mask() {
	test -z "$1" || echo "::add-mask::$1"
}

# holder_in_app is where the program that holds garam's Linux lies in the
# app, as a login item does.
holder_in_app=Contents/Library/LoginItems/garam-linux-holder.app

# only_garam fails where the bundle at $1 holds a link, or a file that is
# not one of garam's own or the text of a licence: no other company's
# program ships in the app.
only_garam() {
	test -d "$1" || fail "no app at $1"
	test -z "$(find "$1" -type l)" || fail "the app holds a link"
	others=$(cd "$1" && find . ! -type d |
		grep -v -x -F \
			-e ./Contents/Info.plist \
			-e ./Contents/MacOS/garam-desktop \
			-e ./Contents/Resources/garam.icns \
			-e ./Contents/Resources/licenses/purego.txt \
			-e ./Contents/Resources/licenses/vz.txt \
			-e ./Contents/embedded.provisionprofile \
			-e "./$holder_in_app/Contents/Info.plist" \
			-e "./$holder_in_app/Contents/MacOS/garam-linux-holder" \
			-e "./$holder_in_app/Contents/embedded.provisionprofile" \
			-e "./$holder_in_app/Contents/_CodeSignature/CodeResources" \
			-e ./Contents/_CodeSignature/CodeResources) || true
	test -z "$others" || fail "the app holds files that are not garam's: $others"
}
