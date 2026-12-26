# shellcheck shell=sh
# The power goes off while a version is on trial.
begins() { on 'signed_in; pc daemon'; }
on "first $v1; pc signed-in; pc open; pc runs $v1; pc ask words w1 'work 3'; pc answered words w1 word 3"

echo '-- once, after the data was moved and before the version was ready'
on "pc fails garam-desktop $v2 hangs; pc close; package $v2; sync; garam-desktop >/dev/null 2>&1 & sleep 5; sync"
power_cut
begins
on "rm ~/fault; pc open; pc runs $v2"

echo '-- twice'
on "pc close; pc fails garam-desktop $v3 hangs; package $v3; garam-desktop >/dev/null 2>&1 & sleep 5; sync"
power_cut
begins
on 'garam-desktop >/dev/null 2>&1 & sleep 5; sync'
power_cut
begins
# The app alone was on trial with it, and the daemon is good.
on "pc open; pc runs $v2 $v3; pc undone garam-desktop $v3"
on "pc ask words w2 'work 3'; pc answered words w2 word 3"

echo '-- while the data is put back'
on "rm ~/fault; pc close; head -c 300M /dev/zero >~/.local/share/garam/desktop/large.db; package $v5"
on "for _ in 1 2; do ! garam-desktop >/dev/null 2>&1; done; pc stops-putting-back; sync"
power_cut
begins
# The package kept the version it replaced, which was undone, and the
# last one that passed.
on "pc open; pc runs $v1 $v5; pc undone garam-desktop $v5; pc ask words w3 'work 3'; pc answered words w3 word 3"
