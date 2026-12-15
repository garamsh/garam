package controller

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/garamsh/garam/bot/operator/internal/machinehost"
	"github.com/garamsh/garam/bot/pkg/placebinding"
)

// machineTokenLife is how long the token the manager writes into a Bot's Machine lives: the shortest the
// API server issues (operator ADR 0110).
const machineTokenLife = 600 * time.Second

// machineTokenRenew is how far into its life a Machine's token is renewed: at 80 %, so the runtime reads
// the next one well before the last expires.
const machineTokenRenew = machineTokenLife * 8 / 10

// MachineConnector gives each garam-owned Bot hosted in a Machine its own credential for the connector's
// bot token server: a token of the Bot's ServiceAccount for interface 6's audience, bound to the marker
// Secret <bot>-machine the Bot controls, and the connector's trust bundle (operator ADR 0110).
type MachineConnector struct {
	// Reader reads the trust bundle, the Bot's ServiceAccount and its marker from the API server as they
	// are now: the manager's cache holds none of them where Bots run in Machines.
	Reader client.Reader
	// Now is the clock. Nil is time.Now.
	Now func() time.Time

	// tokens holds each Bot's last token, by the Bot's UID, until it is renewed.
	tokens sync.Map
}

// machineToken is a token written into a Bot's Machine: for which marker, and when it is renewed.
type machineToken struct {
	token   []byte
	marker  types.UID
	renewAt time.Time
}

// errWaitingForTrust is a Machine's credentials asked for before the connector published its trust.
var errWaitingForTrust = errors.New("the connector has published no trust bundle yet")

// machineCredentials are the Bot's credentials for its Machine, and how soon they are renewed: nil
// where the release gives Machines no connector or the Bot is not garam's, as a Pod of a Bot that is not
// garam's is given no interface 6 credential either. It makes the Bot's ServiceAccount and marker where
// they are missing, and asks the API server for a new token where the one held is of another marker or
// past machineTokenRenew. errWaitingForTrust is a connector that published no trust yet.
func (r *BotReconciler) machineCredentials(ctx context.Context, bot *botv1.Bot) (*machinehost.Credentials, time.Duration, error) {
	m := r.MachineConnector
	management, err := botv1.ManagementOf(bot)
	if m == nil || err != nil || management.Owner() != botv1.OwnerGaram {
		return nil, 0, nil
	}
	trust := &corev1.ConfigMap{}
	err = m.Reader.Get(ctx, client.ObjectKey{Namespace: r.TrustNamespace, Name: r.TrustConfigMap}, trust)
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, 0, fmt.Errorf("read the connector's trust bundle: %w", err)
	}
	bundle := trust.Data[r.TrustKey]
	if bundle == "" {
		return nil, 0, errWaitingForTrust
	}
	account := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: bot.Namespace, Name: bot.Name}}
	if err := r.ensureOwned(ctx, bot, account, func() { applyServiceAccount(bot, account) }); err != nil {
		return nil, 0, err
	}
	marker := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: bot.Namespace, Name: placebinding.Marker(bot.Name)}}
	if err := r.ensureOwned(ctx, bot, marker, func() {
		marker.Labels = botLabels(bot)
		marker.Type = corev1.SecretTypeOpaque
	}); err != nil {
		return nil, 0, err
	}
	now := time.Now
	if m.Now != nil {
		now = m.Now
	}
	held, ok := m.tokens.Load(bot.UID)
	token, _ := held.(machineToken)
	if !ok || token.marker != marker.UID || !now().Before(token.renewAt) {
		request := &authenticationv1.TokenRequest{Spec: authenticationv1.TokenRequestSpec{
			Audiences: []string{r.Audience}, ExpirationSeconds: ptr.To(int64(machineTokenLife / time.Second)),
			BoundObjectRef: &authenticationv1.BoundObjectReference{
				Kind: "Secret", APIVersion: "v1", Name: marker.Name, UID: marker.UID,
			},
		}}
		issuedAt := now()
		if err := r.SubResource("token").Create(ctx, account, request); err != nil {
			return nil, 0, fmt.Errorf("obtain the token of the Bot's Machine: %w", err)
		}
		token = machineToken{token: []byte(request.Status.Token), marker: marker.UID, renewAt: issuedAt.Add(machineTokenRenew)}
		m.tokens.Store(bot.UID, token)
	}
	return &machinehost.Credentials{Token: token.token, Trust: []byte(bundle)}, token.renewAt.Sub(now()), nil
}

// forgetMachineTokens drops the token held for each Bot not in live.
func (r *BotReconciler) forgetMachineTokens(live map[types.UID]bool) {
	if r.MachineConnector == nil {
		return
	}
	r.MachineConnector.tokens.Range(func(uid, _ any) bool {
		if !live[uid.(types.UID)] {
			r.MachineConnector.tokens.Delete(uid)
		}
		return true
	})
}

// ensureOwned reads object live and makes it, applied, where it is missing, controlled by the Bot. One
// that exists is left as it is where the Bot controls it, and refused otherwise, so no token is bound to
// an object another writer holds under the Bot's names.
func (r *BotReconciler) ensureOwned(ctx context.Context, bot *botv1.Bot, object client.Object, apply func()) error {
	kind := fmt.Sprintf("%T", object)
	err := r.MachineConnector.Reader.Get(ctx, client.ObjectKeyFromObject(object), object)
	switch {
	case err == nil:
		if !metav1.IsControlledBy(object, bot) {
			return fmt.Errorf("the %s %s/%s is not the Bot's", kind, object.GetNamespace(), object.GetName())
		}
		return nil
	case !apierrors.IsNotFound(err):
		return fmt.Errorf("read the %s %s/%s: %w", kind, object.GetNamespace(), object.GetName(), err)
	}
	apply()
	if err := controllerutil.SetControllerReference(bot, object, r.Scheme); err != nil {
		return err
	}
	if err := r.Create(ctx, object); err != nil {
		return fmt.Errorf("create the %s %s/%s: %w", kind, object.GetNamespace(), object.GetName(), err)
	}
	return nil
}
