package remote_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/remote"
)

type formVectors struct {
	Encode []struct {
		Name     string       `json:"name"`
		JSON     string       `json:"json"`
		Document remote.Bytes `json:"document,omitempty"`
		Refused  string       `json:"refused,omitempty"`
	} `json:"encode"`
	Names []struct {
		Name  string `json:"name"`
		Valid bool   `json:"valid"`
	} `json:"names"`
	Purposes []struct {
		Purpose remote.Purpose `json:"purpose"`
		Data    remote.Bytes   `json:"data"`
		Input   remote.Bytes   `json:"input"`
		Hash    remote.Hash    `json:"hash"`
	} `json:"purposes"`
	Outer struct {
		Signed    []outerCase[remote.Signed]   `json:"signed"`
		Envelopes []outerCase[remote.Envelope] `json:"envelopes"`
	} `json:"outer"`
}

// outerCase is the object that a document or an envelope travels as, and
// what is read of it.
type outerCase[T any] struct {
	Name string `json:"name"`
	JSON string `json:"json"`
	Read T      `json:"read"`
}

// The documents are written out here by hand, so the writer is not
// held to itself.
const forms = `{
  "encode": [
    {"name": "members are sorted and white space goes", "json": "{ \"b\" : 1,\n \"a\" : [ true , false ], \"B\": {} }", "want": "{\"B\":{},\"a\":[true,false],\"b\":1}"},
    {"name": "the escapes", "json": "{\"s\":\"\\u0022 \\u005c \\u002f \\u0008\\u0009\\u000a\\u000c\\u000d \\u0001\\u001F \\u007f\"}", "want": "{\"s\":\"\\\" \\\\ / \\b\\t\\n\\f\\r \\u0001\\u001f \u007f\"}"},
    {"name": "no other character is escaped", "json": "{\"s\":\"<&> \\u2028 \\ud83d\\udcf1 한\"}", "want": "{\"s\":\"<&> \u2028 📱 한\"}"},
    {"name": "the highest integer", "json": "{\"n\":9007199254740991}", "want": "{\"n\":9007199254740991}"},
    {"name": "one above the highest integer", "json": "{\"n\":9007199254740992}", "refused": "form"},
    {"name": "a negative number", "json": "{\"n\":-1}", "refused": "form"},
    {"name": "a fraction", "json": "{\"n\":1.0}", "refused": "form"},
    {"name": "an exponent", "json": "{\"n\":1e3}", "refused": "form"},
    {"name": "null", "json": "{\"n\":null}", "refused": "form"}
  ],
  "names": [
    {"name": "a", "valid": true},
    {"name": "내 PC (거실)", "valid": true},
    {"name": "", "valid": false},
    {"name": "0123456789012345678901234567890123456789012345678901234567890123", "valid": true},
    {"name": "01234567890123456789012345678901234567890123456789012345678901234", "valid": false},
    {"name": "가나다라마바사아자차카타파하가나다라마바사아자차카타파하가나다라마바사아자차카타파하가나다라마바사아자차카타파하가나다라마바사아", "valid": true},
    {"name": "line\nbreak", "valid": false},
    {"name": "delete\u007f", "valid": false},
    {"name": "soft\u00adhyphen", "valid": false},
    {"name": "arabic\u061cmark", "valid": false},
    {"name": "filler\u115f", "valid": false},
    {"name": "zero\u200bwidth", "valid": false},
    {"name": "right\u202eleft", "valid": false},
    {"name": "word\u2060joiner", "valid": false},
    {"name": "filler\u3164", "valid": false},
    {"name": "mark\ufeff", "valid": false},
    {"name": "filler\uffa0", "valid": false}
  ]
}`

func TestEncode_Vectors(t *testing.T) {
	var made formVectors
	var texts struct {
		Encode []struct {
			Want string `json:"want"`
		} `json:"encode"`
	}
	require.NoError(t, json.Unmarshal([]byte(forms), &made))
	require.NoError(t, json.Unmarshal([]byte(forms), &texts))
	for i, one := range texts.Encode {
		if one.Want != "" {
			made.Encode[i].Document = []byte(one.Want)
		}
	}
	for _, purpose := range []remote.Purpose{remote.PurposeDeviceID, remote.PurposeListEntry} {
		data := []byte(`{"v":1}`)
		made.Purposes = append(made.Purposes, struct {
			Purpose remote.Purpose `json:"purpose"`
			Data    remote.Bytes   `json:"data"`
			Input   remote.Bytes   `json:"input"`
			Hash    remote.Hash    `json:"hash"`
		}{purpose, data, []byte("remote-devices/v1/" + string(purpose) + "\x00" + `{"v":1}`), purpose.Hash(data)})
	}
	signed := remote.Signed{Document: []byte(`{"v":1}`), Signature: []byte("signature")}
	sealed := remote.Envelope{Head: signed.Document, Signature: signed.Signature, Ciphertext: []byte("ciphertext")}
	ended := remote.Envelope{Head: sealed.Head, Signature: sealed.Signature}
	made.Outer.Signed = []outerCase[remote.Signed]{
		{"in its two members", `{"document":"eyJ2IjoxfQ","signature":"c2lnbmF0dXJl"}`, signed},
		{"in another form, with members nobody knows", `{ "signature":"c2lnbmF0dXJl", "new":{"at":1.5,"of":[null]}, "document":"eyJ2IjoxfQ", "last":null }`, signed},
	}
	made.Outer.Envelopes = []outerCase[remote.Envelope]{
		{"in its three members", `{"head":"eyJ2IjoxfQ","signature":"c2lnbmF0dXJl","ciphertext":"Y2lwaGVydGV4dA"}`, sealed},
		{"in another form, with members nobody knows", `{ "ciphertext":"Y2lwaGVydGV4dA", "new":{"at":1.5,"of":[null]}, "head":"eyJ2IjoxfQ", "signature":"c2lnbmF0dXJl", "last":null }`, sealed},
		{"whose ciphertext was deleted, with a member nobody knows", `{"head":"eyJ2IjoxfQ","signature":"c2lnbmF0dXJl","new":true}`, ended},
	}
	file := vectors(t, "documents.json", made)
	for _, tc := range file.Outer.Signed {
		var read remote.Signed
		require.NoError(t, json.Unmarshal([]byte(tc.JSON), &read), tc.Name)
		require.Equal(t, tc.Read, read, tc.Name)
	}
	for _, tc := range file.Outer.Envelopes {
		var read remote.Envelope
		require.NoError(t, json.Unmarshal([]byte(tc.JSON), &read), tc.Name)
		require.Equal(t, tc.Read, read, tc.Name)
	}
	for _, tc := range file.Encode {
		t.Run(tc.Name, func(t *testing.T) {
			read := json.NewDecoder(strings.NewReader(tc.JSON))
			read.UseNumber()
			var value any
			require.NoError(t, read.Decode(&value))
			document, err := remote.Encode(value)
			requireRefused(t, tc.Refused, err)
			require.Equal(t, string(tc.Document), string(document))
		})
	}
	for _, tc := range file.Names {
		require.Equal(t, tc.Valid, remote.ValidName(tc.Name), "%q", tc.Name)
	}
	require.False(t, remote.ValidName("a\xff"))
	for _, tc := range file.Purposes {
		require.Equal(t, []byte(tc.Input), tc.Purpose.Input(tc.Data))
		require.Equal(t, tc.Hash, tc.Purpose.Hash(tc.Data))
	}
}

func TestBytes_OneWritingAlone(t *testing.T) {
	var b remote.Bytes
	require.NoError(t, b.UnmarshalText([]byte("_-8")))
	require.True(t, bytes.Equal([]byte{0xff, 0xef}, b))
	for _, other := range []string{"_-8=", "/+8", "_-9", "_-\n8", "_"} {
		require.Error(t, b.UnmarshalText([]byte(other)), "%q", other)
	}
	require.Error(t, new(remote.RandomID).UnmarshalText([]byte(base64.RawURLEncoding.EncodeToString(make([]byte, 17)))))
	require.Error(t, new(remote.Hash).UnmarshalText([]byte(base64.RawURLEncoding.EncodeToString(make([]byte, 31)))))
}
