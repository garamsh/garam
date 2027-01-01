package bodyworkspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// ErrNoBody is a Pod that is not one a Provider made.
var ErrNoBody = errors.New("bodyworkspace: the Pod is no body's")

// Box is what one container of a body may have a token for. A container that is not in BoxesOf has none.
type Box struct {
	// Connection is the one name the gateway asks for its token by.
	Connection string
	// Tool is the tool server the token is for, and empty where it is for the body's computer.
	Tool string
	// Host is where the token may go, as an EgressPolicy names it.
	Host string
}

// BoxesOf reads from a body's Pod what each of its containers may have a token for, by the container's name.
// It reads the spec the Pod was made with, which nothing in the Pod can change: the declaration may have
// changed since, and the adapter writes the copy in the body's folder.
func BoxesOf(pod *corev1.Pod) (map[string]Box, error) {
	if pod.Labels[labelWorkspace] != pod.Name || pod.Spec.ServiceAccountName != IdentityOf(v1alpha1.Name(pod.Name)) {
		return nil, ErrNoBody
	}
	spec, err := specIn(pod)
	if err != nil {
		return nil, fmt.Errorf("%w: its spec: %w", ErrNoBody, err)
	}
	boxes := map[string]Box{}
	for _, plugin := range spec.Plugins {
		address, _ := plugin.Settings["url"].(string)
		if address == "" {
			continue // the brain, whose key is its own
		}
		host, err := gatewayHostOf(address)
		if err != nil {
			return nil, fmt.Errorf("%w: the address of %s: %w", ErrNoBody, plugin.Name, err)
		}
		box := Box{Connection: connectionOf(plugin.Name), Host: host}
		if box.Connection == toolConnection {
			box.Tool = path.Base(address)
		}
		boxes[plugin.Name] = box
		if plugin.Name == containerComputer {
			boxes[containerAdapter] = box // which ends what a run left in the computer
		}
	}

	return boxes, nil
}

// specIn is the spec in the adapter's environment, as specOf made it.
func specIn(pod *corev1.Pod) (adamSpec, error) {
	for _, container := range pod.Spec.Containers {
		if container.Name != containerAdapter {
			continue
		}
		for _, variable := range container.Env {
			if variable.Name == specVariable {
				var spec adamSpec
				err := json.Unmarshal([]byte(strings.ReplaceAll(variable.Value, "$$", "$")), &spec)
				return spec, err
			}
		}
	}

	return adamSpec{}, errors.New("the adapter has none")
}

// gatewayHostOf is hostOf as an EgressPolicy names it, which means port 443 by naming none. An IP
// address keeps its port, since MICA takes one only with it.
func gatewayHostOf(raw string) (string, error) {
	host, err := hostOf(raw)
	if err != nil {
		return "", err
	}
	name, port, err := net.SplitHostPort(host)
	if err != nil || port != "443" || net.ParseIP(name) != nil {
		return host, err
	}

	return strings.TrimSuffix(host, ":443"), nil
}
