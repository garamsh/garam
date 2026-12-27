package agenthome

import (
	"fmt"
	"path/filepath"
)

// GitNameVariable is the variable in which a place on a person's PC
// names the Bot to its adapter, for the git identity of what the Bot
// commits.
const GitNameVariable = "GARAM_BOT_GIT_NAME"

// gitEmailDomain holds the addresses of the Bots, none of which takes
// mail.
const gitEmailDomain = "users.noreply.garam.sh"

// GitIdentity writes into dir a git configuration that names bot as the
// author of what is committed, and answers the variable by which git
// reads it as its system's. That is the lowest configuration there is,
// so a repository's own user.name, or the Bot's, wins, and the
// /etc/gitconfig of the host is read no longer. Where bot is empty, at a
// place that names none, it writes and answers nothing.
func GitIdentity(dir, bot string) ([]string, error) {
	if bot == "" {
		return nil, nil
	}
	path := filepath.Join(dir, "gitconfig")
	content := fmt.Sprintf("[user]\n\tname = %q\n\temail = %q\n",
		bot, bot+"@"+gitEmailDomain)
	if err := replaceFile(path, content, true); err != nil {
		return nil, fmt.Errorf("write the git identity: %w", err)
	}

	return []string{"GIT_CONFIG_SYSTEM=" + path}, nil
}
