package pluginregistry

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// defaultsFile is garam's chosen list of plugins (garam#3002): the first version's defaults, which
// mvmd's releases build and publish (mvmd ADR 0122 item 14). android waits for the next version.
//
//go:embed defaults.json
var defaultsFile []byte

// Default is one plugin of garam's list.
type Default struct {
	// ID is the Feature's id, the last segment of its repository.
	ID string `json:"id"`
	// Description is a short line, by language: "en" and "ko".
	Description map[string]string `json:"description"`
	// Baked is a plugin the template image already holds: it is shown as included and is never turned
	// off, since turning one off asks mvmd for a restart (bot ADR 0098 decision 3).
	Baked bool `json:"baked,omitempty"`
}

// Repository is the plugin's repository under prefix, the registry and path the defaults are
// published under, such as registry.garam.sh/mvmd/plugins, where every mvmd release publishes them
// (mvmd ADR 0182). The prefix is configuration, never code.
func (d Default) Repository(prefix string) string {
	return strings.TrimRight(prefix, "/") + "/" + d.ID
}

// Defaults answers garam's list, in its order.
func Defaults() []Default {
	var file struct {
		Plugins []Default `json:"plugins"`
	}
	if err := json.Unmarshal(defaultsFile, &file); err != nil {
		panic(fmt.Sprintf("pluginregistry: defaults.json: %v", err))
	}
	return file.Plugins
}
