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
		bot, gitEmail(bot))
	if err := replaceFile(path, content, true); err != nil {
		return nil, fmt.Errorf("write the git identity: %w", err)
	}

	return []string{"GIT_CONFIG_SYSTEM=" + path}, nil
}

func gitEmail(bot string) string { return bot + "@" + gitEmailDomain }

// PersonGit are the variables that keep a commit the Bot's where git reads the person's own configuration,
// which GitIdentity's is below: bot as author and committer, and no commit or tag signed with a key of the
// person's. The rest of that configuration holds. Where bot is empty nothing names one.
func PersonGit(bot string) []string {
	env := []string{
		"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=tag.gpgsign", "GIT_CONFIG_VALUE_1=false",
	}
	if bot == "" {
		return env
	}

	return append(env,
		"GIT_AUTHOR_NAME="+bot, "GIT_AUTHOR_EMAIL="+gitEmail(bot),
		"GIT_COMMITTER_NAME="+bot, "GIT_COMMITTER_EMAIL="+gitEmail(bot),
	)
}
