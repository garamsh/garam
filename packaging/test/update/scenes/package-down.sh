# shellcheck shell=sh
# An administrator puts an older package back, whose daemon speaks an
# older protocol than the runners at work. Their tasks end whole, and
# the bots go on in runners of that daemon.
on "first $v6; pc signed-in; pc open; pc runs $v6"
on "pc ask words w1 'work 45'; pc ask tools t1 'use a tool, work 45'; pc keep but-the-gateway; pc close"
on "package $v1; pc daemon-after $v1; pc same; pc open; pc runs $v1"
on 'pc answered words w1 word 45; pc answered tools t1 tool 45'
on "pc ask words w2 'work 3'; pc answered words w2 word 3; pc ask tools t2 'use a tool, work 3'; pc answered tools t2 tool 3"
