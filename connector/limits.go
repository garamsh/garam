package connector

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/garamsh/garam/lib/errorx"
)

// EnvLimitsFile names the file holding what the default cluster admits.
const EnvLimitsFile = "GARAM_CONNECTOR_LIMITS_FILE"

// Limits is what the default cluster admits. It sets no plan, cap or
// machine size for an organization (ADR-0326).
type Limits struct {
	// WorkspaceProvider names the workspace provider whose machine
	// hosts each bot's process.
	WorkspaceProvider string `json:"workspaceProvider"`
}

// ParseLimits reads and checks the limits file's content.
func ParseLimits(content io.Reader) (Limits, error) {
	var limits Limits
	decoder := json.NewDecoder(content)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&limits); err != nil {
		return Limits{}, invalid(EnvLimitsFile + " is not the limits: " + err.Error())
	}
	if decoder.More() {
		return Limits{}, invalid(EnvLimitsFile + " holds more than one document")
	}
	if limits.WorkspaceProvider == "" {
		return Limits{}, invalid("limits: workspaceProvider is missing")
	}
	return limits, nil
}

// LoadLimits reads the limits file at path with read.
func LoadLimits(path string, read func(string) ([]byte, error)) (Limits, error) {
	content, err := read(path)
	if err != nil {
		return Limits{}, errorx.Wrap(err, "read the limits file",
			errorx.KindInvalidArgument)
	}
	return ParseLimits(bytes.NewReader(content))
}
