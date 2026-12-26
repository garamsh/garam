package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A PC answers each service a Bot declares the connection of its name, which the desktop's egress gateway
// replaces with the Bot's token where a connection's allow list grants it, and answers none for a Bot that
// declares none (interface 7's WS-1 `services`, bot ADR 0108).
func TestServicesOf_AnswersTheConnectionOfEachDeclaredService(t *testing.T) {
	assert.Equal(t, map[string]string{"codehub": "{{connection:codehub}}", "wiki": "{{connection:wiki}}"},
		servicesOf(caller{bot: AccessBot{Services: []string{"codehub", "wiki"}}}))
	assert.Nil(t, servicesOf(caller{}), "a Bot that declares none is answered none")
}
