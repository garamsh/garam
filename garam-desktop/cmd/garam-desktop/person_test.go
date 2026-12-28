package main

import (
	"os/user"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPersonName_IsTheFullNameOrTheAccountsWithoutItsDomain(t *testing.T) {
	assert.Equal(t, "Kim Bora", personName("windows", &user.User{Name: "Kim Bora", Username: `PC\bora`}))
	assert.Equal(t, "bora", personName("windows", &user.User{Username: `PC\bora`}))
	assert.Equal(t, `a\b`, personName("linux", &user.User{Username: `a\b`}))
	assert.Equal(t, "bora", personName("darwin", &user.User{Username: "bora"}))
}
