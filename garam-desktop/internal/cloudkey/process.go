package cloudkey

import (
	"context"
	"os"
	"os/exec"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/processcreds"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
)

// passed are the variables of the app's environment a
// credential_process is given: where the person is, and how their
// keyring and agent are reached.
var passed = []string{
	"USER", "LOGNAME", "SHELL", "LANG", "LC_ALL", "TMPDIR",
	"XDG_RUNTIME_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME",
	"DBUS_SESSION_BUS_ADDRESS", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "SSH_AUTH_SOCK",
	"SystemRoot", "ComSpec", "PATHEXT", "USERPROFILE", "APPDATA", "LOCALAPPDATA",
}

// process is the provider of profile's credentials where they come of a
// credential_process, and false where they come of anything else. The
// library's own gives the command the app's whole environment, its
// input and its error output, and no more of a PATH than the app has.
func (k *Keys) process(cfg aws.Config, home string, c claudesettings.Cloud, profile *config.SharedConfig) (aws.CredentialsProvider, bool) {
	// The profiles a role is assumed from, the first that has its own
	// credentials last.
	chain := []*config.SharedConfig{profile}
	for chain[len(chain)-1].Source != nil {
		chain = append(chain, chain[len(chain)-1].Source)
	}
	end := chain[len(chain)-1]
	sso := end.SSOSession != nil || end.SSOSessionName != "" || end.SSOStartURL != "" ||
		end.SSOAccountID != "" || end.SSORoleName != "" || end.SSORegion != ""
	if end.Credentials.HasKeys() || end.CredentialSource != "" || end.WebIdentityTokenFile != "" ||
		sso || end.LoginSession != "" || end.CredentialProcess == "" {
		return nil, false
	}
	env := []string{"HOME=" + home, "PATH=" + toolPath(os.Getenv("PATH"), home),
		"AWS_PROFILE=" + c.Profile, "AWS_REGION=" + c.Region}
	for _, name := range passed {
		if value, set := os.LookupEnv(name); set {
			env = append(env, name+"="+value)
		}
	}
	var provider aws.CredentialsProvider = processcreds.NewProviderCommand(
		processcreds.NewCommandBuilderFunc(func(ctx context.Context) (*exec.Cmd, error) {
			command := shell(ctx, k.system, end.CredentialProcess)
			command.Env = env
			return command, nil
		}))
	for i := len(chain) - 1; i >= 0; i-- {
		role := chain[i]
		if role.RoleARN == "" {
			continue
		}
		asking := cfg.Copy()
		asking.Credentials = provider
		provider = stscreds.NewAssumeRoleProvider(sts.NewFromConfig(asking), role.RoleARN, func(o *stscreds.AssumeRoleOptions) {
			if role.RoleSessionName != "" {
				o.RoleSessionName = role.RoleSessionName
			}
			if role.ExternalID != "" {
				o.ExternalID = aws.String(role.ExternalID)
			}
			// With no code of a device to give, the call fails.
			if role.MFASerial != "" {
				o.SerialNumber = aws.String(role.MFASerial)
			}
			if role.RoleDurationSeconds != nil {
				o.Duration = *role.RoleDurationSeconds
			}
		})
	}
	return provider, true
}
