package hubtool_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/hubtool"
)

func TestAddresseeOf(t *testing.T) {
	const self = "grn:acme/iam/bot/reg-1f"
	for name, tt := range map[string]struct {
		m    hubtool.Message
		want hubtool.Addressee
		why  string
	}{
		"mail to a bot":              {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:acme/iam/bot/refund"}, want: hubtool.Addressee{Slug: "refund"}},
		"mail to a seat":             {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:acme/iam/seat/2e"}, want: hubtool.Addressee{Slug: "2e", Seat: true}},
		"a chat to a person":         {m: hubtool.Message{Kind: hubtool.KindChat, To: "grn:root/iam/user/kim"}},
		"an answer to a person":      {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:root/iam/user/kim", ReplyTo: "m1"}},
		"mail to a person":           {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:root/iam/user/kim"}, why: "a person is mailed only in answer"},
		"a chat to a bot":            {m: hubtool.Message{Kind: hubtool.KindChat, To: "grn:acme/iam/bot/refund"}, why: "send the chat"},
		"itself":                     {m: hubtool.Message{Kind: hubtool.KindMail, To: self}, why: "someone else"},
		"its own seat":               {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:acme/iam/seat/1f"}, why: "someone else"},
		"me":                         {m: hubtool.Message{Kind: hubtool.KindMail, To: "me"}, why: "someone else"},
		"a seat of another's":        {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:other/iam/seat/1f"}, why: "of your organization"},
		"a bot of another's":         {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:other/iam/bot/refund"}, why: "of your organization"},
		"a team":                     {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:acme/iam/group/pay"}, want: hubtool.Addressee{Slug: "pay", Team: true}},
		"a chat to a team":           {m: hubtool.Message{Kind: hubtool.KindChat, To: "grn:acme/iam/group/pay"}, why: "a team is mailed"},
		"a team of another's":        {m: hubtool.Message{Kind: hubtool.KindMail, To: "grn:other/iam/group/pay"}, why: "of your organization"},
		"a name garam does not give": {m: hubtool.Message{Kind: hubtool.KindMail, To: "refund"}, why: "of your organization"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := hubtool.AddresseeOf(self, tt.m)
			assert.Equal(t, tt.want, got)
			if tt.why == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.why)
		})
	}
}
