package v1alpha1

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// toolName is an MCP tool's name as TOOLS-1 admits it.
var toolName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// CheckToolList is TOOLS-1's rule for a list: at most MaxTools, each named once by an MCP tool name,
// each with an input schema that is an object of type object, and instructions of at most MaxInstructions bytes.
func CheckToolList(list ToolList) error {
	if len(list.Tools) > MaxTools {
		return fmt.Errorf("a list holds at most %d tools", MaxTools)
	}
	if len(list.Instructions) > MaxInstructions {
		return fmt.Errorf("instructions hold at most %d bytes", MaxInstructions)
	}
	seen := map[string]bool{}
	for _, tool := range list.Tools {
		switch {
		case !toolName.MatchString(tool.Name):
			return fmt.Errorf("%q is no tool name", tool.Name)
		case seen[tool.Name]:
			return fmt.Errorf("the list names %q twice", tool.Name)
		}
		seen[tool.Name] = true
		var schema struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil || schema.Type != "object" {
			return fmt.Errorf("%s: inputSchema is no object of type object", tool.Name)
		}
		if len(tool.Annotations) > 0 && !isObject(tool.Annotations) {
			return fmt.Errorf("%s: annotations is no object", tool.Name)
		}
	}
	return nil
}

// ReadToolAnswer is CALL-5's rule for an answer's body: at most MaxToolPayload bytes, a content list
// of objects each with a string type, and structuredContent an object where it is given.
func ReadToolAnswer(data []byte) (ToolAnswer, error) {
	var answer ToolAnswer
	if len(data) > MaxToolPayload {
		return answer, fmt.Errorf("an answer is at most %d bytes", MaxToolPayload)
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return answer, err
	}
	if answer.Content == nil {
		return answer, errors.New("an answer carries content")
	}
	for _, block := range answer.Content {
		var typed struct {
			Type *string `json:"type"`
		}
		if err := json.Unmarshal(block, &typed); err != nil || typed.Type == nil || *typed.Type == "" {
			return answer, errors.New("a content block is an object with a string type")
		}
	}
	if len(answer.StructuredContent) > 0 && !isObject(answer.StructuredContent) {
		return answer, errors.New("structuredContent is no object")
	}
	return answer, nil
}

// ToolError is the tool error the harness is answered with code (CALL-8).
func ToolError(code, text string) ToolAnswer {
	block, _ := json.Marshal(map[string]string{"type": "text", "text": code + ": " + text})
	return ToolAnswer{Content: []json.RawMessage{block}, IsError: true}
}

func isObject(raw json.RawMessage) bool {
	var v map[string]json.RawMessage
	return bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) && json.Unmarshal(raw, &v) == nil
}
