package v1alpha1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The bounds of the files a message carries (MSG-10).
const (
	// MaxMessageFiles is the most files one message carries.
	MaxMessageFiles = 10
	// MaxFileBytes is the most one file holds.
	MaxFileBytes = 10 << 20
	// MaxFilesBytes is the most all of a message's files hold together.
	MaxFilesBytes = 25 << 20
	// MaxFileName is the longest name of a file, in bytes.
	MaxFileName = 255
	// MaxFileType is the longest media type of a file, in bytes.
	MaxFileType = 127
)

// CheckFiles refuses files that MSG-10 does not take: more than MaxMessageFiles, a file past
// MaxFileBytes or all past MaxFilesBytes, a name that is no single path component, one that two files
// share, or a media type that is no printable text. The error names a file's position and the rule,
// never its content.
func CheckFiles(files []MessageFile) error {
	if len(files) > MaxMessageFiles {
		return fmt.Errorf("a message carries at most %d files", MaxMessageFiles)
	}
	seen := map[string]bool{}
	total := 0
	for i, f := range files {
		if err := checkFileName(f.Name); err != nil {
			return fmt.Errorf("file %d: %w", i+1, err)
		}
		if seen[f.Name] {
			return fmt.Errorf("file %d: another file of the message has its name", i+1)
		}
		seen[f.Name] = true
		if len(f.Type) > MaxFileType || !printable(f.Type) {
			return fmt.Errorf("file %d: the type is at most %d printable bytes", i+1, MaxFileType)
		}
		if len(f.Data) > MaxFileBytes {
			return fmt.Errorf("file %d: a file is at most %d bytes", i+1, MaxFileBytes)
		}
		total += len(f.Data)
	}
	if total > MaxFilesBytes {
		return fmt.Errorf("the files are at most %d bytes in all", MaxFilesBytes)
	}
	return nil
}

// checkFileName refuses a name that is not valid UTF-8 of 1 to MaxFileName bytes, holds a separator, a
// control character or a NUL, or is "." or "..": it is one component, so a path made of it stays in
// its directory.
func checkFileName(name string) error {
	switch {
	case name == "" || len(name) > MaxFileName:
		return fmt.Errorf("a name is 1 to %d bytes", MaxFileName)
	case !utf8.ValidString(name):
		return fmt.Errorf("a name is valid UTF-8")
	case name == "." || name == "..":
		return fmt.Errorf("a name is no directory's")
	case strings.ContainsAny(name, `/\`) || !printable(name):
		return fmt.Errorf("a name holds no separator or control character")
	}
	return nil
}

// printable says whether s holds no control or format character.
func printable(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}

// BodyLimit is the largest body a server must read of a request: MaxMessageBody for the PUT that gives
// a message, which carries files (MSG-10), and MaxBody for any other (T-7).
func BodyLimit(method, path string) int64 {
	rest, ok := strings.CutPrefix(path, Prefix+"/objects/Bot/")
	if ok && method == http.MethodPut {
		if parts := strings.Split(rest, "/"); len(parts) == 3 && parts[1] == "messages" {
			return MaxMessageBody
		}
	}
	return MaxBody
}

// DecodeNewMessage reads the body of a message's PUT, ignoring members it does not know (T-6). It
// counts the files before it decodes any of them, so a body naming more than MaxMessageFiles is
// refused without a byte of theirs decoded; the rest of MSG-10 is CheckFiles'.
func DecodeNewMessage(data []byte) (NewMessage, error) {
	var head struct {
		Content         string            `json:"content"`
		Suggest         bool              `json:"suggest"`
		Environment     map[string]string `json:"environment"`
		Files           []json.RawMessage `json:"files"`
		Conversation    string            `json:"conversation"`
		Earlier         string            `json:"earlier"`
		SandboxOnly     bool              `json:"sandboxOnly"`
		ScreenConfirmed bool              `json:"screenConfirmed"`
		GitHubRefused   bool              `json:"githubRefused"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return NewMessage{}, fmt.Errorf("the body is not JSON: %v", err)
	}
	if len(head.Files) > MaxMessageFiles {
		return NewMessage{}, fmt.Errorf("a message carries at most %d files", MaxMessageFiles)
	}
	given := NewMessage{
		Content: head.Content, Suggest: head.Suggest, Environment: head.Environment,
		Conversation: head.Conversation, Earlier: head.Earlier, SandboxOnly: head.SandboxOnly,
		ScreenConfirmed: head.ScreenConfirmed, GitHubRefused: head.GitHubRefused,
	}
	for i, raw := range head.Files {
		var f MessageFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return NewMessage{}, fmt.Errorf("file %d is not a file: %v", i+1, err)
		}
		given.Files = append(given.Files, f)
	}
	return given, nil
}
