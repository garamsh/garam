//go:build !linux

package hostworkspace

import (
	"context"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// FetchGitHub refuses: the host sandbox runs on Linux alone.
func (p *Provider) FetchGitHub(context.Context, v1alpha1.Name, GitHubFetch) (GitHubFetched, error) {
	return GitHubFetched{}, supported()
}

// PushGitHub refuses: the host sandbox runs on Linux alone.
func (p *Provider) PushGitHub(context.Context, v1alpha1.Name, GitHubPush) (string, error) {
	return "", supported()
}
