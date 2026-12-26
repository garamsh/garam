# shellcheck shell=sh
# The release that people have is put back while the keeper of this
# tree's gateway still waits for its next app. The app of before has the
# gateway's sockets for its own once the keeper is gone.
on "first $v1; pc signed-in; pc open; pc runs $v1; pc gateways 1; pc token-answer; pc close KILL"
on "pc gateways 1; package $before; pc daemon-after $before; pc open; pc runs $before"
on "pc gateways 0 180; pc token-answer; pc close; pc open; pc token-answer"
on "pc ask words w1 'work 3'; pc answered words w1 word 3"
