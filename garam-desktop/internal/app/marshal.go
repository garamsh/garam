package app

import (
	"encoding/json"

	"github.com/garamsh/garam/lib/errorx"
)

// codedError is what a bound call's error carries to the page as its
// cause: the stable code the page words in the person's language, and
// the values its words fill in.
type codedError struct {
	Code   string            `json:"code"`
	Params map[string]string `json:"params,omitempty"`
}

// MarshalError is the error marshaler of the Wails application. An
// error with a code reaches the page with that code and its params; any
// other keeps Wails' default, which carries only its text.
func MarshalError(err error) []byte {
	code, params, ok := errorx.CodeOf(err)
	if !ok {
		return nil
	}
	out, jsonErr := json.Marshal(codedError{Code: code, Params: params})
	if jsonErr != nil {
		return nil
	}
	return out
}
