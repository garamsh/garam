//go:build chart

package chart

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// garamOffValues turn garam off: the connector registers nothing and serves interface 7 alone (ADR
// 0099 decision 3).
var garamOffValues = []string{"--set=connector.garamURL=", "--set=connector.garamRoot.configMap="}

// garamParts are what a render holds of garam: the connector's garam arguments, the identity Secret
// and the right on it, and the garam volumes.
// workloadIdentityVolume is the volume and mount of the connector's workload proof.
const workloadIdentityVolume = "workload-identity"

func garamParts(t *testing.T, objects []unstructured.Unstructured) []string {
	t.Helper()
	var found []string
	connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
	for _, arg := range connector.Spec.Template.Spec.Containers[0].Args {
		for _, flag := range []string{
			"--garam-", "--registration-token-file", "--report-only", "--rotation-period", "--identity-secret",
			"--trust-policy-access", "--workload-",
		} {
			if strings.HasPrefix(arg, flag) {
				found = append(found, "argument "+arg)
			}
		}
	}
	for _, volume := range connector.Spec.Template.Spec.Volumes {
		if volume.Name == "garam-root" || volume.Name == "registration" || volume.Name == workloadIdentityVolume {
			found = append(found, "volume "+volume.Name)
		}
	}
	if hasSecret(objects, "garam-connector-identity") {
		found = append(found, "the identity Secret")
	}
	for _, rule := range connectorRules(t, objects) {
		if slices.Contains(rule.ResourceNames, "garam-connector-identity") {
			found = append(found, "the right on the identity Secret")
		}
	}
	return found
}

// writes are the connector's writes of interface 1's kinds in a watched namespace.
func writes(t *testing.T, objects []unstructured.Unstructured) []right {
	t.Helper()
	var found []right
	for _, namespace := range watched {
		for _, r := range rights(roles(t, objects)[namespace+"/"+releaseName+"-connector-watched"].Rules) {
			if r.group == liveBotGet.group && !slices.Contains(readVerbs, r.verb) {
				found = append(found, r)
			}
		}
	}
	return found
}

func TestChart_RendersNothingOfGaramWithGaramOff(t *testing.T) {
	// Control: with garam on, each part is rendered.
	on := render(t)
	if got := garamParts(t, on); len(got) != 15 {
		t.Fatalf("with garam on the render holds %q, want the eleven arguments, three volumes, Secret and right", got)
	}
	if len(writes(t, on)) == 0 {
		t.Fatal("with garam on the connector writes no Bot")
	}

	off := render(t, garamOffValues...)
	if got := garamParts(t, off); len(got) != 0 {
		t.Errorf("with garam off the render holds %q", got)
	}
	if got := writes(t, off); len(got) != 0 {
		t.Errorf("with garam off the connector may still write %v, though it applies nothing", got)
	}
	want := []string{dnsEgress, apiEgress}
	if got := egress(policy(t, off, "connector").Spec.Egress); strings.Join(got, ";") != strings.Join(want, ";") {
		t.Errorf("with garam off the connector's egress = %q, want %q", got, want)
	}
	if args := workspaceArgs(t, render(t, append(slices.Clone(garamOffValues), workspaceValues...)...)); !slices.Contains(
		args, "--workspace-namespace="+workspaceNamespace) {
		t.Errorf("with garam off the connector is not given its workspaces: %v", args)
	}
}

func TestChart_RefusesGaramHalfOnAndAProxyWithGaramOff(t *testing.T) {
	if _, err := template(t, garamOffValues...); err != nil {
		t.Fatalf("control: garam off renders: %v", err)
	}
	for name, test := range map[string]struct {
		set  []string
		want string
	}{
		"a URL without a root": {[]string{"--set=connector.garamRoot.configMap="}, "set together"},
		"a root without a URL": {[]string{"--set=connector.garamURL="}, "set together"},
		"a proxy with garam off": {append(slices.Clone(garamOffValues), valueSets["proxy"]...),
			"proxy.url is set where garam is off"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := template(t, test.set...); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("a render with %v = %v, want refused with %q", test.set, err, test.want)
			}
		})
	}
}

// mailboxValues render garam's controller binding, garam's mailbox.
// The URL is not the origin, as behind a proxy, and garam's root is under a key other than the default.
var mailboxValues = []string{
	"--set=connector.garamMachine.url=https://garam-machine.proxy-side.example:8443",
	"--set=connector.garamMachine.origin=https://machine.garam.example",
	"--set=connector.garamRoot.key=root.pem",
}

// mailboxProxyValues render garam's controller binding through a proxy.
var mailboxProxyValues = append(slices.Clone(mailboxValues),
	"--set=proxy.url=http://proxy.example:3128", "--set=proxy.cidr=10.9.0.0/24")

// controllerValues render a controller binding of the place's own, example, its trust under the
// default key.
var controllerValues = []string{`--set-json=controllers=[{"name":"example",` +
	`"messageSourceUrl":"https://messages.example.test","messageOrigin":"https://messages.example.test",` +
	`"trust":{"configMap":"example-trust"}}]`}

// managerArgs are the manager's arguments in a render.
func managerArgs(t *testing.T, objects []unstructured.Unstructured) []string {
	t.Helper()
	manager := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-manager")
	return manager.Spec.Template.Spec.Containers[0].Args
}

// bindings are the controller bindings a render gives the manager, decoded from its ConfigMap, nil
// where it renders none, and the manager's arguments that name them.
func bindings(t *testing.T, objects []unstructured.Unstructured) ([]map[string]any, []string) {
	t.Helper()
	var args []string
	for _, arg := range managerArgs(t, objects) {
		for _, flag := range []string{"--controller-", "--mailbox-", "--garam-root-", "--bot-https-proxy", "--bot-no-proxy"} {
			if strings.HasPrefix(arg, flag) {
				args = append(args, arg)
			}
		}
	}
	for _, object := range objects {
		if object.GetKind() != configMapKind || object.GetName() != releaseName+"-controllers" {
			continue
		}
		data, _, _ := unstructured.NestedString(object.Object, "data", "bindings.json")
		var found []map[string]any
		if err := json.Unmarshal([]byte(data), &found); err != nil {
			t.Fatalf("the bindings file: %v", err)
		}
		return found, args
	}
	return nil, args
}

func TestChart_GivesTheManagerTheControllerBindingsGaramsAmongThem(t *testing.T) {
	garam := map[string]any{
		"name": "garam", "messageSourceUrl": "https://garam-machine.proxy-side.example:8443",
		"messageOrigin": "https://machine.garam.example",
		"trust":         map[string]any{"configMap": "garam-root", "key": "root.pem"},
	}
	proxied := maps.Clone(garam)
	proxied["httpsProxy"] = "http://proxy.example:3128"
	proxied["noProxy"] = "garam-connector.garam-system.svc,.svc,.cluster.local,localhost,127.0.0.1"
	example := map[string]any{
		"name": "example", "messageSourceUrl": "https://messages.example.test",
		"messageOrigin": "https://messages.example.test",
		"trust":         map[string]any{"configMap": "example-trust", "key": "ca.crt"},
	}
	for name, test := range map[string]struct {
		set  []string
		want []map[string]any
	}{
		"no binding":         {nil, nil},
		"garam's, direct":    {valueSets["mailbox"], []map[string]any{garam}},
		"garam's, proxied":   {valueSets["mailbox proxy"], []map[string]any{proxied}},
		"the place's own":    {valueSets["controllers"], []map[string]any{example}},
		"both, garam's last": {append(slices.Clone(mailboxValues), controllerValues...), []map[string]any{example, garam}},
	} {
		t.Run(name, func(t *testing.T) {
			objects := render(t, test.set...)
			got, args := bindings(t, objects)
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("the manager's bindings = %v, want %v", got, test.want)
			}
			wantArgs := []string(nil)
			if test.want != nil {
				wantArgs = []string{"--controller-bindings-file=/etc/garam-connector/controllers/bindings.json"}
			}
			if !slices.Equal(args, wantArgs) {
				t.Errorf("the manager's binding arguments = %q, want %q", args, wantArgs)
			}
			var read []string
			for _, rule := range roles(t, objects)[releaseNamespace+"/"+releaseName+"-manager"].Rules {
				if slices.Equal(rule.Verbs, readVerbs) && len(rule.ResourceNames) == 1 &&
					rule.ResourceNames[0] != "garam-connector-trust" {
					read = append(read, rule.ResourceNames[0])
				}
			}
			var wantRead []string
			for _, binding := range test.want {
				wantRead = append(wantRead, binding["trust"].(map[string]any)["configMap"].(string))
			}
			if !slices.Equal(read, wantRead) {
				t.Errorf("the manager reads the trusts %q, want %q, each by name alone", read, wantRead)
			}
		})
	}
}

func TestChart_RefusesABindingWithoutTheConnectorMisnamedOrHalfDefined(t *testing.T) {
	if _, err := template(t, controllerValues...); err != nil {
		t.Fatalf("control: the binding renders: %v", err)
	}
	binding := func(entries string) []string { return []string{"--set-json=controllers=[" + entries + "]"} }
	whole := `"messageSourceUrl":"https://m.example","messageOrigin":"https://m.example","trust":{"configMap":"t"}`
	for name, test := range map[string]struct {
		set  []string
		want string
	}{
		caseConnectorOff: {append(slices.Clone(controllerValues), connectorOffFlag),
			"where the connector is off"},
		"named cluster":         {binding(`{"name":"cluster",` + whole + `}`), "not a DNS label other than cluster"},
		"named by no DNS label": {binding(`{"name":"Example",` + whole + `}`), "not a DNS label other than cluster"},
		"named twice": {binding(`{"name":"example",` + whole + `},{"name":"example",` + whole + `}`),
			"named twice"},
		"named garam beside garam's": {append(binding(`{"name":"garam",`+whole+`}`), mailboxValues...),
			"named twice, or is garam's"},
		"no message source": {binding(`{"name":"example","messageOrigin":"https://m.example","trust":{"configMap":"t"}}`),
			"needs messageSourceUrl"},
		"no trust": {binding(`{"name":"example","messageSourceUrl":"https://m.example","messageOrigin":"https://m.example"}`),
			"needs trust.configMap"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := template(t, test.set...); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("a render with %v = %v, want refused with %q", test.set, err, test.want)
			}
		})
	}
}

func TestChart_RefusesTheMailboxHalfSetOrWithoutGaramOrTheConnector(t *testing.T) {
	if _, err := template(t, mailboxValues...); err != nil {
		t.Fatalf("control: the mailbox renders: %v", err)
	}
	for name, test := range map[string]struct {
		set  []string
		want string
	}{
		"a URL without an origin": {mailboxValues[:1], "set together, or neither is"},
		"an origin without a URL": {mailboxValues[1:2], "set together, or neither is"},
		"an origin with a trailing slash": {append(slices.Clone(mailboxValues),
			"--set=connector.garamMachine.origin=https://machine.garam.example/"), "with no path or trailing slash"},
		"an origin with an uppercase host": {append(slices.Clone(mailboxValues),
			"--set=connector.garamMachine.origin=https://Machine.garam.example"), "with no path or trailing slash"},
		"a proxy with a credential": {append(slices.Clone(mailboxValues),
			"--set=proxy.url=http://user:pass@proxy.example:3128", "--set=proxy.cidr=10.9.0.0/24"),
			"proxy.url carries a credential"},
		caseGaramOff: {append(slices.Clone(mailboxValues), garamOffValues...), "where garam is off"},
		caseConnectorOff: {append(slices.Clone(mailboxValues), connectorOffFlag),
			"where the connector is off"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := template(t, test.set...); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("a render with %v = %v, want refused with %q", test.set, err, test.want)
			}
		})
	}
}

// connectorRules are the rules of the connector's Role in the release namespace.
func connectorRules(t *testing.T, objects []unstructured.Unstructured) []rbacv1.PolicyRule {
	t.Helper()
	return roles(t, objects)[releaseNamespace+"/"+releaseName+"-connector"].Rules
}

func hasSecret(objects []unstructured.Unstructured, name string) bool {
	return slices.ContainsFunc(objects, func(o unstructured.Unstructured) bool {
		return o.GetKind() == secretKind && o.GetNamespace() == releaseNamespace && o.GetName() == name
	})
}

// By default, with garam on, the connector reads the declared kinds' definitions by name, and nothing
// else: the one cluster right a default render holds is get on those two CustomResourceDefinitions, bound
// to the connector's ServiceAccount alone (operator ADR 0115, ADR 0121). connector.readDefinitions=false,
// garam off or the connector off renders none.
func TestChart_GrantsTheConnectorTheDefinitionsReadAloneByDefault(t *testing.T) {
	objects := render(t)
	name := releaseName + "-connector-definitions"
	if found := forbidden(objects); !slices.Equal(found, definitionsRead) {
		t.Fatalf("the cluster rights rendered = %q, want the connector's definitions ClusterRole and its binding", found)
	}
	role := named[rbacv1.ClusterRole](t, objects, "ClusterRole", "", name)
	want := []rbacv1.PolicyRule{{
		APIGroups: []string{"apiextensions.k8s.io"}, Resources: []string{"customresourcedefinitions"},
		ResourceNames: []string{"bots.bot.garam.sh", "workspaces.bot.garam.sh"},
		Verbs:         []string{verbGet},
	}}
	if !reflect.DeepEqual(role.Rules, want) {
		t.Errorf("the ClusterRole's rules = %+v, want %+v", role.Rules, want)
	}
	binding := named[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding", "", name)
	if binding.RoleRef.Name != name || len(binding.Subjects) != 1 ||
		binding.Subjects[0].Name != releaseName+"-connector" || binding.Subjects[0].Namespace != releaseNamespace {
		t.Errorf("the ClusterRoleBinding binds %s to %+v, want %s to the connector's ServiceAccount alone",
			binding.RoleRef.Name, binding.Subjects, name)
	}
	for without, args := range map[string][]string{
		"connector.readDefinitions=false": {"--set=connector.readDefinitions=false"},
		caseGaramOff:                      garamOffValues,
		caseConnectorOff:                  {connectorOffFlag},
	} {
		if found := forbidden(render(t, args...)); len(found) > 0 {
			t.Errorf("with %s the chart renders %q, want no cluster right", without, found)
		}
	}
}

// With the agent-sandbox place and garam on, the connector lists the cluster's ModelProviders: list alone
// on modelproviders, bound to the connector's ServiceAccount alone, and no right on a Secret
// (operator ADR 0120). Without the place, with garam off, or with connector.readModelProviders=false, the
// chart renders none.
func TestChart_GrantsTheConnectorTheModelProvidersReadWhereItsWorkspacesUseThem(t *testing.T) {
	objects := render(t, sandboxWorkspaceValues...)
	name := releaseName + "-connector-model-providers"
	role := named[rbacv1.ClusterRole](t, objects, "ClusterRole", "", name)
	want := []rbacv1.PolicyRule{{
		APIGroups: []string{sandboxGroup}, Resources: []string{"modelproviders"}, Verbs: []string{verbList},
	}}
	if !reflect.DeepEqual(role.Rules, want) {
		t.Errorf("the ClusterRole's rules = %+v, want %+v", role.Rules, want)
	}
	binding := named[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding", "", name)
	if binding.RoleRef.Name != name || len(binding.Subjects) != 1 ||
		binding.Subjects[0].Name != releaseName+"-connector" || binding.Subjects[0].Namespace != releaseNamespace {
		t.Errorf("the ClusterRoleBinding binds %s to %+v, want %s to the connector's ServiceAccount alone",
			binding.RoleRef.Name, binding.Subjects, name)
	}
	for without, args := range map[string][]string{
		"the place":                    nil,
		"garam":                        append(slices.Clone(garamOffValues), sandboxWorkspaceValues...),
		"connector.readModelProviders": append(slices.Clone(sandboxWorkspaceValues), "--set=connector.readModelProviders=false"),
	} {
		for _, found := range forbidden(render(t, args...)) {
			if slices.Contains(modelProvidersRead, found) {
				t.Errorf("without %s the chart renders %q, want no read of the model providers", without, found)
			}
		}
	}
}

// connector.trustPolicy.access gives the connector its right on the cluster's TrustPolicy and no other
// beside the definitions read: none, the default, renders no cluster right; read renders get, list and
// watch on trustpolicies; write adds create and update; each bound to the connector's ServiceAccount
// alone, and the connector told the access it holds, which it reports (operator ADR 0116,
// cluster-connection REP-13). With garam off the chart renders none, and it refuses an access it does
// not name.
func TestChart_GrantsTheConnectorTheTrustPolicyRightItsAccessNames(t *testing.T) {
	name := releaseName + "-connector-trust-policy"
	for access, verbs := range map[string][]string{
		"none":  nil,
		"read":  {verbGet, verbList, verbWatch},
		"write": {verbGet, verbList, verbWatch, verbCreate, verbUpdate},
	} {
		t.Run(access, func(t *testing.T) {
			objects := render(t, "--set=connector.trustPolicy.access="+access)
			connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
			if args := connector.Spec.Template.Spec.Containers[0].Args; !slices.Contains(args,
				"--trust-policy-access="+access) {
				t.Errorf("the connector's arguments = %q, want --trust-policy-access=%s", args, access)
			}
			found := beyondDefinitionsRead(objects)
			if verbs == nil {
				if len(found) > 0 {
					t.Errorf("with access none the chart renders %q, want no cluster right", found)
				}
				return
			}
			if !slices.Equal(found, []string{"ClusterRole " + name, "ClusterRoleBinding " + name}) {
				t.Fatalf("the cluster rights rendered = %q, want the connector's TrustPolicy ClusterRole and its binding", found)
			}
			role := named[rbacv1.ClusterRole](t, objects, "ClusterRole", "", name)
			want := []rbacv1.PolicyRule{{
				APIGroups: []string{"sandbox.garam.sh"}, Resources: []string{"trustpolicies"}, Verbs: verbs,
			}}
			if !reflect.DeepEqual(role.Rules, want) {
				t.Errorf("the ClusterRole's rules = %+v, want %+v", role.Rules, want)
			}
			binding := named[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding", "", name)
			if binding.RoleRef.Name != name || len(binding.Subjects) != 1 ||
				binding.Subjects[0].Name != releaseName+"-connector" || binding.Subjects[0].Namespace != releaseNamespace {
				t.Errorf("the ClusterRoleBinding binds %s to %+v, want %s to the connector's ServiceAccount alone",
					binding.RoleRef.Name, binding.Subjects, name)
			}
			if found := forbidden(render(t, append(slices.Clone(garamOffValues),
				"--set=connector.trustPolicy.access="+access)...)); len(found) > 0 {
				t.Errorf("with garam off the chart renders %q, want no cluster right", found)
			}
		})
	}
	if _, err := template(t, "--set=connector.trustPolicy.access=admin"); err == nil ||
		!strings.Contains(err.Error(), "connector.trustPolicy.access must be none, read or write") {
		t.Errorf("helm template with access admin = %v, want refused", err)
	}
}

// The manager runs garam's Bots alone only where the connector is connected to garam (garam ADR 0442
// decision 14).
func TestChart_TellsTheManagerWhetherTheConnectorIsConnectedToGaram(t *testing.T) {
	const flag = "--garam-connected"
	if got := managerArgs(t, render(t)); !slices.Contains(got, flag) {
		t.Errorf("with garam on the manager's arguments = %v, want %s", got, flag)
	}
	for name, args := range map[string][]string{caseGaramOff: garamOffValues, caseConnectorOff: {connectorOffFlag}} {
		if got := managerArgs(t, render(t, args...)); slices.Contains(got, flag) {
			t.Errorf("%s: the manager is given %s", name, flag)
		}
	}
}
