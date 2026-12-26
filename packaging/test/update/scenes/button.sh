# shellcheck shell=sh
# One press, while one bot writes and one runs a tool. No process of
# theirs ends, no line is lost, and the package stays as it was.
on "first $v1; pc signed-in; pc open; pc released $v2; pc offered $v2"
on "pc ask words w1 'work 60'; pc ask tools t1 'use a tool, work 60'; pc keep"
on "pc press Update; pc runs $v2; pc same; test \"\$(pc installed)\" = $v1"
on 'pc answered words w1 word 60; pc answered tools t1 tool 60'
on "pc ask words w2 'work 3'; pc answered words w2 word 3"
