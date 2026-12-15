package automation

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/garamsh/garam/lib/errorx"
)

// fence opens and closes the head of an automation's file.
const fence = "---"

// Marshal writes r as its file: the spec at the top, between "---"
// lines, one "key: value" a line with the value in JSON, which YAML
// reads too, as a Cowork node's file is (ADR-0290); the instruction
// after them. The ID is the file's name and the status is kept beside
// it, so neither is written.
func Marshal(r Resource) ([]byte, error) {
	raw, err := json.Marshal(r.Spec)
	if err != nil {
		return nil, errorx.Wrap(err, "write an automation")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	var out bytes.Buffer
	out.WriteString(fence + "\n")
	if _, err := dec.Token(); err != nil {
		return nil, errorx.Wrap(err, "write an automation")
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, errorx.Wrap(err, "write an automation")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, errorx.Wrap(err, "write an automation")
		}
		if string(value) == "null" {
			continue
		}
		out.WriteString(key.(string) + ": ")
		out.Write(value)
		out.WriteString("\n")
	}
	out.WriteString(fence + "\n")
	out.WriteString(r.Instruction)
	out.WriteString("\n")
	return out.Bytes(), nil
}

// Unmarshal reads an automation's file: its spec and its instruction.
// A file with no head, a head naming no bot, or a key no spec has is
// ErrFile.
func Unmarshal(data []byte) (Resource, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, fence+"\n") {
		return Resource{}, ErrFile
	}
	rest := text[len(fence)+1:]
	end := strings.Index(rest, "\n"+fence+"\n")
	if end < 0 {
		return Resource{}, ErrFile
	}
	var obj strings.Builder
	obj.WriteString("{")
	for i, line := range strings.Split(rest[:end], "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return Resource{}, errorx.Wrap(ErrFile, "a line of the head is not \"key: value\"")
		}
		if i > 0 {
			obj.WriteString(",")
		}
		k, err := json.Marshal(strings.TrimSpace(key))
		if err != nil {
			return Resource{}, errorx.Wrap(err, "read an automation's head")
		}
		obj.Write(k)
		obj.WriteString(":")
		obj.WriteString(value)
	}
	obj.WriteString("}")
	dec := json.NewDecoder(strings.NewReader(obj.String()))
	dec.DisallowUnknownFields()
	var r Resource
	if err := dec.Decode(&r.Spec); err != nil {
		return Resource{}, errorx.Wrap(ErrFile, "read an automation's head: "+err.Error())
	}
	if r.Spec.Bot == "" {
		return Resource{}, ErrFile
	}
	body := rest[end+len(fence)+2:]
	r.Instruction = strings.TrimSuffix(body, "\n")
	return r, nil
}
