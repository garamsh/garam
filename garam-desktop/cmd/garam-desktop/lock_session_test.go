package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSessionLock(t *testing.T) {
	for name, test := range map[string]struct {
		said sessionLock
		want bool
	}{
		"no session to read":  {want: true},
		"the member left out": {said: sessionLock{read: true}},
		"set":                 {said: sessionLock{read: true, named: true, known: true, set: true}, want: true},
		"not set":             {said: sessionLock{read: true, named: true, known: true}},
		"of another kind":     {said: sessionLock{read: true, named: true}, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, test.want, test.said.locked())
		})
	}
}
