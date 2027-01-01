// Package bodytoken is the tokens of the containers of the bots' bodies (bot ADR 0153 decision 11). The egress
// gateway asks for each as its container needs it, and no token is written into a body's Pod. What a container
// may have is read from the Pod itself at each request, so a connector that starts again answers as before.
package bodytoken

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/utils/ptr"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"

	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const (
	// computerTokenLife is the life of a token for a body's computer: the shortest the API server makes, and
	// the longest the bodies' admission policy lets through.
	computerTokenLife = 10 * time.Minute
	// subjectsKept is how long a Bot's subjects are kept past the call that brought them. Its process brings
	// them again each minute.
	subjectsKept = 10 * time.Minute
	// placeholder is what the workspace access answers in place of a token.
	placeholder = "{sandbox-route:body}"
)

// ErrNoWay is a tool's token asked for a Bot that has not one way open.
var ErrNoWay = errors.New("the bot has no one way open")

// Ways is the Bots' ways (bot ADR 0149).
type Ways interface {
	// AtWay is whether the Bot of uid has one way open, and no other.
	AtWay(uid string) bool
	// OpenWayToken answers a token of bot's controller-mode entry tool by the one way it has open, and opens
	// none: ErrNoWay where it has not one.
	OpenWayToken(ctx context.Context, bot workspaceaccess.Bot, uid, tool string) (access.Token, error)
}

// Tools answers the tools a Bot has now. workspaceaccess.Service is one.
type Tools interface {
	Tool(ctx context.Context, bot workspaceaccess.Bot, uid, provider, name string) (workspaceaccess.PlaceTool, bool, error)
}

// Config is what a Service is made from.
type Config struct {
	Kube kubernetes.Interface
	// Namespace is the bodies' own, and ComputerNamespace the Sandboxes'.
	Namespace, ComputerNamespace string
	// Audience is the node API's.
	Audience string
	// Workspace and Bot are the token broker's: whose a Sandbox is, and the Bots this record applied.
	Workspace func(ctx context.Context, namespace, name string) (tokenbroker.Workspace, bool, error)
	Bot       func(namespace, name string) (tokenbroker.Bot, bool)
	// Place is the bodies' place at Tools, and Issuer its tool proxy.
	Place  string
	Tools  Tools
	Issuer workspaceaccess.ToolIssuer
	Ways   Ways
	// Now is time.Now when nil.
	Now func() time.Time
}

// Service grants the containers of the bots' bodies their tokens.
type Service struct {
	cfg Config

	mu sync.Mutex
	// subjects are the Bots' own tokens for their federated tools, by the Bot's uid.
	subjects map[string]kept
}

// kept are a Bot's subjects, by tool name, until they are forgotten.
type kept struct {
	byTool map[string]string
	until  time.Time
}

var (
	_ tokenbroker.Bodies    = (*Service)(nil)
	_ workspaceaccess.Boxes = (*Service)(nil)
)

// New returns a Service under cfg.
func New(cfg Config) (*Service, error) {
	switch {
	case cfg.Kube == nil || cfg.Workspace == nil || cfg.Bot == nil || cfg.Tools == nil || cfg.Issuer == nil || cfg.Ways == nil:
		return nil, errors.New("bodytoken: Kube, Workspace, Bot, Tools, Issuer and Ways are required")
	case cfg.Namespace == "" || cfg.ComputerNamespace == "" || cfg.Audience == "" || cfg.Place == "":
		return nil, errors.New("bodytoken: the two namespaces, the node API's audience and the place are required")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Service{cfg: cfg, subjects: map[string]kept{}}, nil
}

// Placeholder implements workspaceaccess.Boxes.
func (s *Service) Placeholder() string { return placeholder }

// KeepSubjects implements workspaceaccess.Boxes.
func (s *Service) KeepSubjects(uid string, subjects map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.cfg.Now()
	maps.DeleteFunc(s.subjects, func(_ string, k kept) bool { return !now.Before(k.until) })
	if len(subjects) == 0 {
		delete(s.subjects, uid)
		return
	}
	s.subjects[uid] = kept{byTool: maps.Clone(subjects), until: now.Add(subjectsKept)}
}

// subject is the Bot of uid's own token for tool.
func (s *Service) subject(uid, tool string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.subjects[uid]
	if !s.cfg.Now().Before(k.until) {
		return "", false
	}
	subject, ok := k.byTool[tool]

	return subject, ok
}

// Grant implements tokenbroker.Bodies.
func (s *Service) Grant(ctx context.Context, asks tokenbroker.Box, connection string) (tokenbroker.Grant, error) {
	pod, err := s.pod(ctx, asks)
	if err != nil {
		return tokenbroker.Grant{}, err
	}
	boxes, err := bodyworkspace.BoxesOf(pod)
	if err != nil {
		return tokenbroker.Grant{}, fmt.Errorf("%w: %w", tokenbroker.ErrNotGranted, err)
	}
	box, ok := boxes[asks.Container]
	if !ok || box.Connection != connection {
		return tokenbroker.Grant{}, fmt.Errorf("%w: it has none by that name", tokenbroker.ErrNotGranted)
	}
	bot, uid, err := s.botOf(ctx, pod.Name)
	if err != nil {
		return tokenbroker.Grant{}, err
	}
	grant := tokenbroker.Grant{Bot: uid, Hosts: []string{box.Host}}
	if box.Tool == "" {
		grant.Issue = func(ctx context.Context) (string, time.Duration, error) { return s.computerToken(ctx, pod) }
		return grant, nil
	}
	grant.OfRun = true
	grant.Issue = func(ctx context.Context) (string, time.Duration, error) { return s.toolToken(ctx, bot, uid, box.Tool) }

	return grant, nil
}

// pod is the body's Pod that asks. One that ends is given nothing, as the Bot may be at another engine's run.
func (s *Service) pod(ctx context.Context, asks tokenbroker.Box) (*corev1.Pod, error) {
	if asks.Namespace != s.cfg.Namespace || asks.PodUID == "" {
		return nil, fmt.Errorf("%w: it is in no body's namespace", tokenbroker.ErrNotGranted)
	}
	pod, err := s.cfg.Kube.CoreV1().Pods(s.cfg.Namespace).Get(ctx, asks.Pod, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return nil, fmt.Errorf("%w: its Pod is gone", tokenbroker.ErrNotGranted)
	case err != nil:
		return nil, fmt.Errorf("read the box's Pod: %w", err)
	case string(pod.UID) != asks.PodUID:
		return nil, fmt.Errorf("%w: its Pod was made again", tokenbroker.ErrNotGranted)
	case asks.Node == "" || pod.Spec.NodeName != asks.Node:
		// A gateway asks for the containers of its own node alone.
		return nil, fmt.Errorf("%w: its Pod is not known to be on the gateway's node", tokenbroker.ErrNotGranted)
	case pod.DeletionTimestamp != nil:
		return nil, fmt.Errorf("%w: its Pod ends", tokenbroker.ErrNotGranted)
	}

	return pod, nil
}

// botOf is the Bot whose body name is, as its computer's Sandbox names it and garam declares it.
func (s *Service) botOf(ctx context.Context, name string) (workspaceaccess.Bot, string, error) {
	computer, ok, err := s.cfg.Workspace(ctx, s.cfg.ComputerNamespace, name)
	switch {
	case err != nil:
		return workspaceaccess.Bot{}, "", fmt.Errorf("read the body's computer: %w", err)
	case !ok:
		return workspaceaccess.Bot{}, "", fmt.Errorf("%w: its body has no computer", tokenbroker.ErrNotGranted)
	}
	declared, ok := s.cfg.Bot(computer.BotNamespace, computer.BotName)
	if !ok || declared.UID != computer.BotUID {
		return workspaceaccess.Bot{}, "", fmt.Errorf("%w: its Bot is not one garam declares here", tokenbroker.ErrNotGranted)
	}

	return workspaceaccess.Bot{Namespace: computer.BotNamespace, Name: computer.BotName}, declared.UID, nil
}

// computerToken is a token of the body's identity for the node API, which ends with pod.
func (s *Service) computerToken(ctx context.Context, pod *corev1.Pod) (string, time.Duration, error) {
	answer, err := s.cfg.Kube.CoreV1().ServiceAccounts(s.cfg.Namespace).CreateToken(
		ctx, bodyworkspace.IdentityOf(workspace.Name(pod.Name)), &authenticationv1.TokenRequest{
			Spec: authenticationv1.TokenRequestSpec{
				Audiences:         []string{s.cfg.Audience},
				ExpirationSeconds: ptr.To(int64(computerTokenLife / time.Second)),
				BoundObjectRef:    &authenticationv1.BoundObjectReference{APIVersion: "v1", Kind: "Pod", Name: pod.Name, UID: pod.UID},
			},
		}, metav1.CreateOptions{})
	if err != nil {
		return "", 0, fmt.Errorf("make the body's token for its computer: %w", err)
	}

	return answer.Status.Token, answer.Status.ExpirationTimestamp.Sub(s.cfg.Now()), nil
}

// toolToken is a token of bot's tool, by the way bot has open.
func (s *Service) toolToken(ctx context.Context, bot workspaceaccess.Bot, uid, name string) (string, time.Duration, error) {
	tool, ok, err := s.cfg.Tools.Tool(ctx, bot, uid, s.cfg.Place, name)
	switch {
	case err != nil:
		return "", 0, fmt.Errorf("read the bot's tools: %w", err)
	case !ok:
		return "", 0, fmt.Errorf("%w: the bot has no tool %q now", tokenbroker.ErrNotGranted, name)
	}
	token, err := s.issue(ctx, bot, uid, tool)
	if errors.Is(err, ErrNoWay) {
		return "", 0, fmt.Errorf("%w: %w", tokenbroker.ErrNoRun, err)
	}
	if err != nil {
		return "", 0, fmt.Errorf("obtain the token of the tool %q: %w", name, err)
	}
	if token.Token == "" {
		return "", 0, fmt.Errorf("the issuer answered no token of the tool %q", name)
	}

	return token.Token, time.Duration(token.ExpiresIn) * time.Second, nil
}

func (s *Service) issue(ctx context.Context, bot workspaceaccess.Bot, uid string, tool workspaceaccess.PlaceTool) (access.Token, error) {
	if tool.Controller {
		return s.cfg.Ways.OpenWayToken(ctx, bot, uid, tool.Name)
	}
	if !s.cfg.Ways.AtWay(uid) {
		return access.Token{}, ErrNoWay
	}
	subjects := map[string]string{}
	if tool.Audience != "" {
		subject, ok := s.subject(uid, tool.Name)
		if !ok {
			return access.Token{}, errors.New("the bot's process brought no token of its own for it yet")
		}
		subjects[tool.Name] = subject
	}
	issued, err := s.cfg.Issuer.ToolTokens(ctx, bot, uid, []workspaceaccess.PlaceTool{tool}, subjects)

	return issued[tool.Name], err
}
