{{/*
The names every object shares. One release per namespace: the connector's Service, Secret and
ConfigMap names are its flags' defaults, which the manager's flags name too.
*/}}
{{- define "garam-connector.serviceName" -}}garam-connector{{- end -}}
{{- define "garam-connector.identitySecret" -}}garam-connector-identity{{- end -}}
{{- define "garam-connector.trustConfigMap" -}}garam-connector-trust{{- end -}}
{{- define "garam-connector.certificateSecret" -}}garam-connector-bot-token{{- end -}}
{{/* The Secrets the key pins are kept in, as a JSON list, divided by Bot (ADR 0131). Another number begins
every pin again, which refuses the credentials issued before it. */}}
{{- define "garam-connector.keyPinsSecrets" -}}
{{- $names := list -}}
{{- range $i := until 16 }}{{ $names = append $names (printf "garam-connector-key-pins-%d" $i) }}{{ end -}}
{{- toJson $names -}}
{{- end -}}
{{- define "garam-connector.claimName" -}}garam-connector-claim{{- end -}}
{{- define "garam-connector.audience" -}}garam-connector{{- end -}}
{{- define "garam-connector.botTokenPort" -}}8443{{- end -}}
{{- define "garam-connector.workspaceAudience" -}}garam-workspace{{- end -}}
{{- define "garam-connector.toolProxyService" -}}garam-tool-proxy{{- end -}}
{{- define "garam-connector.toolProxySigningSecret" -}}garam-tool-proxy-signing-key{{- end -}}
{{- define "garam-connector.toolProxyServingSecret" -}}garam-tool-proxy-serving{{- end -}}
{{- define "garam-connector.toolProxyTrustConfigMap" -}}garam-tool-proxy-trust{{- end -}}
{{- define "garam-connector.toolProxyAudience" -}}garam-tool-proxy{{- end -}}
{{/* The connector's port the tool proxy relays the declared bots' task tools to (interface 8's CTRL-4),
which the chart serves where garam and the tool proxy are both on. */}}
{{- define "garam-connector.toolRelayPort" -}}8445{{- end -}}
{{- define "garam-connector.toolProxyPort" -}}8443{{- end -}}
{{- define "garam-connector.toolProxyIssuePort" -}}8444{{- end -}}
{{/* The label the Pod provider gives every workspace Pod (pkg/podworkspace). */}}
{{- define "garam-connector.workspaceLabel" -}}bot.garam.sh/workspace{{- end -}}

{{/* The release a claim names, <release-namespace>/<release-name> (CLAIM-1). */}}
{{- define "garam-connector.release" -}}{{ .Release.Namespace }}/{{ .Release.Name }}{{- end -}}

{{/*
The watched namespaces, as a list. At least one is required, and the release namespace is refused: the
manager's rights in a watched namespace would let it run a Pod there as the connector and take its
credential (operator ADR 0114).
*/}}
{{- define "garam-connector.watched" -}}
{{- $watched := .Values.watchNamespaces | default list | uniq -}}
{{- if not $watched -}}
{{- fail "watchNamespaces is required: name the namespaces your bots run in, each one other than the release namespace" -}}
{{- else if has .Release.Namespace $watched -}}
{{- fail (printf "watchNamespaces holds the release namespace %s: the manager could run a Pod there as the connector and take its credential" .Release.Namespace) -}}
{{- end -}}
{{- toJson $watched -}}
{{- end -}}

{{- define "garam-connector.labels" -}}
app.kubernetes.io/part-of: garam-connector
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/* The selector of one program's Pods; the argument is a dict of root and program. */}}
{{- define "garam-connector.selector" -}}
app.kubernetes.io/name: {{ .program }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
{{- end -}}

{{/* image refuses a reference not pinned by digest; the argument is a dict of name and ref. */}}
{{- define "garam-connector.image" -}}
{{- if not (regexMatch "^[a-z0-9]([a-z0-9._/:-]*[a-z0-9])?:[A-Za-z0-9_][A-Za-z0-9._-]*@sha256:[0-9a-f]{64}$" .ref) -}}
{{- fail (printf "images.%s must be <repository>:<tag>@sha256:<digest>, and is %q" .name .ref) -}}
{{- end -}}
{{- .ref -}}
{{- end -}}

{{/* The Pod-wide security context PodSecurity restricted admits (ADR 0091 decision 7). */}}
{{- define "garam-connector.podSecurity" -}}
runAsNonRoot: true
runAsUser: 65532
runAsGroup: 65532
seccompProfile:
  type: RuntimeDefault
{{- end -}}

{{- define "garam-connector.containerSecurity" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: ["ALL"]
{{- end -}}

{{/* The DNS egress rule. */}}
{{- define "garam-connector.dnsEgress" -}}
- to:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: {{ .Values.dns.namespace }}
      podSelector:
        matchLabels:
          {{- toYaml .Values.dns.podSelector | nindent 10 }}
  ports:
    - protocol: UDP
      port: 53
    - protocol: TCP
      port: 53
{{- end -}}

{{/* The API server egress rule; apiServer.cidr is required. */}}
{{- define "garam-connector.apiServerEgress" -}}
- to:
    - ipBlock:
        cidr: {{ required "apiServer.cidr is required: the address range the Kubernetes API is reached at" .Values.apiServer.cidr }}
  ports:
    - protocol: TCP
      port: {{ .Values.apiServer.port }}
{{- end -}}

{{/* The metrics ingress rule, where metrics are on. */}}
{{- define "garam-connector.metricsIngress" -}}
{{- if .Values.metrics.enabled }}
{{- if not .Values.metrics.from }}
{{- fail "metrics.from is required where metrics are enabled: name who scrapes them" }}
{{- end }}
- from:
    {{- toYaml .Values.metrics.from | nindent 4 }}
  ports:
    - protocol: TCP
      port: {{ .Values.metrics.port }}
{{- end }}
{{- end -}}


{{/*
readModelProviders answers "true" where the connector reads the cluster's ModelProviders:
connector.readModelProviders, with garam on and the agent-sandbox place on, whose workspaces alone use one.
*/}}
{{- define "garam-connector.readModelProviders" -}}
{{- if and .Values.connector.readModelProviders .Values.workspaces.agentSandbox.namespace (include "garam-connector.garamOn" .) -}}
true
{{- end -}}
{{- end -}}

{{/*
garamOn answers "true" where the connector connects to garam: connector.garamURL and
connector.garamRoot.configMap are set together. Neither set, garam is off: the connector registers
nothing and reaches no garam (ADR 0099 decision 3), so a proxy to garam is refused.
*/}}
{{- define "garam-connector.garamOn" -}}
{{- $c := .Values.connector -}}
{{- if and $c.garamURL $c.garamRoot.configMap -}}
true
{{- else if or $c.garamURL $c.garamRoot.configMap -}}
{{- fail "connector.garamURL and connector.garamRoot.configMap are set together, or neither is and garam is off" -}}
{{- else if .Values.proxy.url -}}
{{- fail "proxy.url is set where garam is off: the proxy is how the connector reaches garam" -}}
{{- end -}}
{{- end -}}

{{/*
workspaceEgress renders a workspaces.<provider>.egress list as the connector's
<cidr>/<protocol>/<port>[-<port>] rules, and refuses one without a rule to port 53, so a workspace
resolves its URLs' names (ADR 0099 decision 7). The argument is a dict of name and rules.
*/}}
{{- define "garam-connector.workspaceEgress" -}}
{{- $rules := list -}}
{{- $dns := false -}}
{{- range .rules -}}
{{- $port := required (printf "workspaces.%s.egress: each rule names a port" $.name) .port | int -}}
{{- $end := .endPort | default $port | int -}}
{{- if and (le $port 53) (ge $end 53) -}}{{- $dns = true -}}{{- end -}}
{{- $range := ternary (printf "%d" $port) (printf "%d-%d" $port $end) (eq $port $end) -}}
{{- $rules = append $rules (printf "%s/%s/%s" (required (printf "workspaces.%s.egress: each rule names a cidr" $.name) .cidr) (required (printf "workspaces.%s.egress: each rule names a protocol" $.name) .protocol) $range) -}}
{{- end -}}
{{- if not $dns -}}
{{- fail (printf "workspaces.%s.egress must include a rule to port 53, so a workspace resolves its URLs' names" .name) -}}
{{- end -}}
{{- join "," $rules -}}
{{- end -}}

{{/*
workspacesOn answers "true" where the connector serves the bots' workspaces, and refuses a partial
configuration as the connector does, so a render does not ship one it would refuse at start. It also
refuses the old workspaces.<provider>.modelGatewayURL, which a render would otherwise ignore without a word.
*/}}
{{- define "garam-connector.workspacesOn" -}}
{{- $w := .Values.workspaces -}}
{{- range $provider := list "pod" "agentSandbox" -}}
{{- if hasKey (index $w $provider) "modelGatewayURL" -}}
{{- fail (printf "workspaces.%s.modelGatewayURL is now workspaces.%s.egressLLMURL: garam runs no model gateway, and the URL names the LLM listener of the egress gateway" $provider $provider) -}}
{{- end -}}
{{- end -}}
{{- if and .Values.connector.enabled $w.namespace -}}
{{- $watched := include "garam-connector.watched" . | fromJsonArray -}}
{{- if has $w.namespace (append $watched .Release.Namespace) -}}
{{- fail (printf "workspaces.namespace %s is the release namespace or a watched one" $w.namespace) -}}
{{- end -}}
{{- $sandbox := $w.agentSandbox -}}
{{- if $sandbox.namespace -}}
{{- if has $sandbox.namespace (concat $watched (list .Release.Namespace $w.namespace)) -}}
{{- fail (printf "workspaces.agentSandbox.namespace %s is the release namespace, a watched one or workspaces.namespace" $sandbox.namespace) -}}
{{- end -}}
{{- else if or $sandbox.egressLLMURL $sandbox.toolProxyURL -}}
{{- fail "workspaces.agentSandbox is set without workspaces.agentSandbox.namespace" -}}
{{- end -}}
true
{{- else if and .Values.connector.enabled (or .Values.images.workspaceHelper .Values.images.agents $w.pod.egressLLMURL $w.pod.toolProxyURL $w.pod.egress $w.agentSandbox.namespace $w.agentSandbox.egressLLMURL $w.agentSandbox.toolProxyURL) -}}
{{- fail "images.workspaceHelper, images.agents, workspaces.pod or workspaces.agentSandbox is set without workspaces.namespace" -}}
{{- end -}}
{{- end -}}

{{/*
workspaceProvider is the provider new workspaces are made at: workspaces.provider, or the Pod provider
where it is the only one that is on.
*/}}
{{- define "garam-connector.workspaceProvider" -}}
{{- $w := .Values.workspaces -}}
{{- if and (eq $w.provider "agent-sandbox") (not $w.agentSandbox.namespace) -}}
{{- fail "workspaces.provider is agent-sandbox without workspaces.agentSandbox.namespace" -}}
{{- else if has $w.provider (list "pod" "agent-sandbox") -}}
{{- $w.provider -}}
{{- else if $w.provider -}}
{{- fail (printf "workspaces.provider %q is neither pod nor agent-sandbox" $w.provider) -}}
{{- else if $w.agentSandbox.namespace -}}
{{- fail "workspaces.provider is required where workspaces.agentSandbox.namespace is set: pod or agent-sandbox" -}}
{{- else -}}
pod
{{- end -}}
{{- end -}}

{{/*
machineOn answers "true" where a Bot of garam's controller binding long-polls garam for its chat turns:
connector.garamMachine.url and .origin are set together, with garam and the connector on. One without the other, or either with
garam or the connector off, is refused. So is an origin of another spelling than garam's issuer, which
would refuse every proof, and a proxy.url carrying a credential, which every such Bot's Pod would
hold.
*/}}
{{- define "garam-connector.machineOn" -}}
{{- $m := .Values.connector.garamMachine -}}
{{- if and $m.url $m.origin -}}
{{- if not .Values.connector.enabled -}}
{{- fail "connector.garamMachine is set where the connector is off: a Bot reaches no garam token without it" -}}
{{- else if not (include "garam-connector.garamOn" .) -}}
{{- fail "connector.garamMachine is set where garam is off" -}}
{{- else if not (regexMatch "^https://([a-z0-9.-]+|\\[[0-9a-f:.]+\\])(:[0-9]+)?$" $m.origin) -}}
{{- fail "connector.garamMachine.origin is https://<lowercase host>[:<port>], with no path or trailing slash" -}}
{{- else if regexMatch "^[^/]*//[^/]*@" .Values.proxy.url -}}
{{- fail "proxy.url carries a credential, which every Pod of a Bot of garam's binding would hold, where connector.garamMachine is set" -}}
{{- end -}}
true
{{- else if or $m.url $m.origin -}}
{{- fail "connector.garamMachine.url and connector.garamMachine.origin are set together, or neither is" -}}
{{- end -}}
{{- end -}}

{{/*
controllers answers, as a JSON array, the place's controller bindings the manager reads in
--controller-bindings-file (operator ADR 0113): the controllers value, and garam's binding, named garam,
where machineOn answers true, its trust garam's root and its proxy proxy.url. A binding needs the
connector, which serves each Bot of one its controller's token, and a name of its own, a DNS label other
than cluster; one named garam is refused where garam's binding is rendered.
*/}}
{{- define "garam-connector.controllers" -}}
{{- $bindings := list -}}
{{- $names := dict -}}
{{- range .Values.controllers -}}
{{- if not $.Values.connector.enabled -}}
{{- fail "controllers is set where the connector is off: a Bot of a binding reaches no controller token without it" -}}
{{- end -}}
{{- if or (eq (toString .name) "cluster") (not (regexMatch "^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$" (toString .name))) -}}
{{- fail (printf "controllers: %q is not a DNS label other than cluster" (toString .name)) -}}
{{- end -}}
{{- if hasKey $names .name -}}
{{- fail (printf "controllers: the binding %s is named twice, or is garam's" .name) -}}
{{- end -}}
{{- $_ := set $names .name true -}}
{{- $trust := required (printf "controllers: the binding %s needs trust.configMap" .name) (dig "trust" "configMap" "" .) -}}
{{- $binding := dict "name" .name
    "messageSourceUrl" (required (printf "controllers: the binding %s needs messageSourceUrl" .name) .messageSourceUrl)
    "messageOrigin" (required (printf "controllers: the binding %s needs messageOrigin" .name) .messageOrigin)
    "trust" (dict "configMap" $trust "key" (dig "trust" "key" "ca.crt" .)) -}}
{{- with .httpsProxy }}{{ $_ := set $binding "httpsProxy" . }}{{ end -}}
{{- with .noProxy }}{{ $_ := set $binding "noProxy" . }}{{ end -}}
{{- $bindings = append $bindings $binding -}}
{{- end -}}
{{- if include "garam-connector.machineOn" . -}}
{{- if hasKey $names "garam" -}}
{{- fail "controllers: the binding garam is named twice, or is garam's" -}}
{{- end -}}
{{- $m := .Values.connector.garamMachine -}}
{{- $garam := dict "name" "garam" "messageSourceUrl" $m.url "messageOrigin" $m.origin
    "trust" (dict "configMap" .Values.connector.garamRoot.configMap "key" .Values.connector.garamRoot.key) -}}
{{- if .Values.proxy.url -}}
{{- $_ := set $garam "httpsProxy" .Values.proxy.url -}}
{{- $_ := set $garam "noProxy" (include "garam-connector.botNoProxy" .) -}}
{{- end -}}
{{- $bindings = append $bindings $garam -}}
{{- end -}}
{{- toJson $bindings -}}
{{- end -}}

{{/*
botNoProxy is what a Pod of a Bot of garam's binding reaches directly where it reaches garam through proxy.url:
the connector's Service and the cluster's own names.
*/}}
{{- define "garam-connector.botNoProxy" -}}
{{ include "garam-connector.serviceName" . }}.{{ .Release.Namespace }}.svc,.svc,.cluster.local,localhost,127.0.0.1
{{- end -}}

{{/*
toolProxyOn answers "true" where the chart runs the tool proxy for the Pod workspaces (operator ADR
0101): toolProxy.enabled, with the bots' workspaces on. The proxy then is the Pod workspaces' tool
proxy, so workspaces.pod.toolProxyURL, which names another, is refused. Its namespace is its own: one
the release, a watched or the workspace namespace is would give another program
rights over the tools' credentials, the proxy's keys or its roots. A cluster that enforces no
NetworkPolicy would leave both surfaces open to every Pod, and is refused too. The Bots' tool Secrets
are in toolProxy.credentialsNamespace, apart from the proxy's keys and roots, so the manager, which
writes them, holds no right where those are. It is refused where it is the proxy's namespace or one of
those its own is refused as.
*/}}
{{- define "garam-connector.toolProxyOn" -}}
{{- if .Values.toolProxy.enabled -}}
{{- $namespace := .Values.toolProxy.namespace -}}
{{- $watched := include "garam-connector.watched" . | fromJsonArray -}}
{{- $taken := append (append $watched .Release.Namespace) .Values.workspaces.namespace -}}
{{- if not (include "garam-connector.workspacesOn" .) -}}
{{- fail "toolProxy.enabled needs the bots' workspaces: set workspaces.namespace, with the connector on" -}}
{{- else if .Values.workspaces.pod.toolProxyURL -}}
{{- fail "workspaces.pod.toolProxyURL is set where toolProxy is enabled: the Pod workspaces use the chart's proxy" -}}
{{- else if not $namespace -}}
{{- fail "toolProxy.namespace is required where toolProxy is enabled: the proxy runs in a namespace of its own" -}}
{{- else if has $namespace $taken -}}
{{- fail (printf "toolProxy.namespace %s is the release namespace, a watched one or the workspace namespace" $namespace) -}}
{{- else if not .Values.toolProxy.credentialsNamespace -}}
{{- fail "toolProxy.credentialsNamespace is required where toolProxy is enabled: the Bots' tool Secrets are in a namespace of their own" -}}
{{- else if has .Values.toolProxy.credentialsNamespace (append $taken $namespace) -}}
{{- fail (printf "toolProxy.credentialsNamespace %s is the proxy's namespace, the release namespace, a watched one or the workspace namespace" .Values.toolProxy.credentialsNamespace) -}}
{{- else if not .Values.workspaces.pod.enforcesNetworkPolicy -}}
{{- fail "toolProxy.enabled needs workspaces.pod.enforcesNetworkPolicy: the proxy's NetworkPolicy keeps its surfaces to the connector and the workspaces" -}}
{{- end -}}
{{- $sandbox := .Values.workspaces.agentSandbox -}}
{{- if and $sandbox.namespace (not $sandbox.toolProxyURL) -}}
{{- if not $sandbox.egressProxyURL -}}
{{- fail "workspaces.agentSandbox.egressProxyURL is required where the agent-sandbox place uses the chart's tool proxy: a Sandbox reaches it through the egress gateway's proxy alone" -}}
{{- else if not (include "garam-connector.sandboxToolProxyNodes" .) -}}
{{- fail "the agent-sandbox place reaches the chart's tool proxy from its node: set workspaces.agentSandbox.toolProxyNodes.cidr or .cilium, or workspaces.agentSandbox.nodeAPI.cidr" -}}
{{- end -}}
{{- end -}}
true
{{- end -}}
{{- end -}}

{{/*
sandboxToolProxyURL is the tool proxy the agent-sandbox place's workspaces reach: workspaces.agentSandbox.toolProxyURL
where it is set, and else, where the chart runs the tool proxy (operator ADR 0123), the proxy's own
complete Service name, https://<service>.<namespace>.svc, which a Sandbox names in its EgressPolicy
and reaches through the egress gateway's proxy.
*/}}
{{- define "garam-connector.sandboxToolProxyURL" -}}
{{- $sandbox := .Values.workspaces.agentSandbox -}}
{{- if $sandbox.toolProxyURL -}}
{{- $sandbox.toolProxyURL -}}
{{- else if include "garam-connector.toolProxyOn" . -}}
https://{{ include "garam-connector.toolProxyService" . }}.{{ .Values.toolProxy.namespace }}.svc
{{- end -}}
{{- end -}}

{{/*
sandboxToolProxyNodes answers the CIDR of the nodes a Sandbox's connection reaches the chart's tool proxy
from, which the mvmd egress gateway makes on the node: workspaces.agentSandbox.toolProxyNodes.cidr, else
nodeAPI.cidr, the nodes' range too. Empty where only toolProxyNodes.cilium names them.
*/}}
{{- define "garam-connector.sandboxToolProxyNodes" -}}
{{- $sandbox := .Values.workspaces.agentSandbox -}}
{{- if $sandbox.toolProxyNodes.cilium -}}
cilium
{{- else -}}
{{- $sandbox.toolProxyNodes.cidr | default $sandbox.nodeAPI.cidr -}}
{{- end -}}
{{- end -}}

{{/*
The connector's right on the cluster's TrustPolicy (operator ADR 0116): none, read or write, refused
otherwise.
*/}}
{{- define "garam-connector.trustPolicyAccess" -}}
{{- $access := .Values.connector.trustPolicy.access | default "none" -}}
{{- if not (has $access (list "none" "read" "write")) -}}
{{- fail (printf "connector.trustPolicy.access must be none, read or write, and is %q" $access) -}}
{{- end -}}
{{- $access -}}
{{- end -}}

{{/*
garam-connector.usageSenders is --usage-senders: each connector.usage.senders entry's
<namespace>/<serviceAccount>, comma-separated (operator ADR 0119). The senders need garam on, since only a
report carries what they send.
*/}}
{{- define "garam-connector.usageSenders" -}}
{{- if not (include "garam-connector.garamOn" .) -}}
{{- fail "connector.usage.senders needs garam on: only a report to garam carries what they send" -}}
{{- end -}}
{{- $senders := list -}}
{{- range .Values.connector.usage.senders -}}
{{- $namespace := required "each connector.usage.senders entry needs namespace" .namespace -}}
{{- $account := required "each connector.usage.senders entry needs serviceAccount" .serviceAccount -}}
{{- $senders = append $senders (printf "%s/%s" $namespace $account) -}}
{{- end -}}
{{- join "," $senders -}}
{{- end -}}

{{/*
garam-connector.tokenBrokerSenders is --token-broker-senders: each connector.tokenBroker.senders entry's
<namespace>/<serviceAccount>, comma-separated (garam root ADR-0344). The broker asks garam for each token
and serves the agent-sandbox place's workspaces alone, so it needs garam on and that place.
*/}}
{{- define "garam-connector.tokenBrokerSenders" -}}
{{- if not (include "garam-connector.garamOn" .) -}}
{{- fail "connector.tokenBroker.senders needs garam on: the broker asks garam for each token" -}}
{{- end -}}
{{- if not (and (include "garam-connector.workspacesOn" .) .Values.workspaces.agentSandbox.namespace) -}}
{{- fail "connector.tokenBroker.senders needs workspaces.agentSandbox.namespace: the broker serves that place's workspaces alone" -}}
{{- end -}}
{{- $senders := list -}}
{{- range .Values.connector.tokenBroker.senders -}}
{{- $namespace := required "each connector.tokenBroker.senders entry needs namespace" .namespace -}}
{{- $account := required "each connector.tokenBroker.senders entry needs serviceAccount" .serviceAccount -}}
{{- if not (or .podLabels .cidr) -}}
{{- fail "each connector.tokenBroker.senders entry needs podLabels or cidr" -}}
{{- end -}}
{{- $senders = append $senders (printf "%s/%s" $namespace $account) -}}
{{- end -}}
{{- join "," $senders -}}
{{- end -}}

{{/*
garam-connector.tokenBrokerCANamespaces is connector.tokenBroker.caNamespaces as a JSON array, where the
connector is on and serves senders, and [] otherwise: the namespaces the connector writes its serving
certificates to as <release>-token-broker under ca.crt (garam#3131). Each must be a sender's namespace, where
a gateway mounts it, and not the release namespace, whose gateway reads the trust ConfigMap itself.
*/}}
{{- define "garam-connector.tokenBrokerCANamespaces" -}}
{{- $c := .Values.connector -}}
{{- $out := list -}}
{{- if and $c.enabled $c.tokenBroker.senders -}}
{{- $senders := list -}}
{{- range $c.tokenBroker.senders -}}{{- $senders = append $senders .namespace -}}{{- end -}}
{{- range $c.tokenBroker.caNamespaces -}}
{{- if eq . $.Release.Namespace -}}
{{- fail (printf "connector.tokenBroker.caNamespaces holds the release namespace %s: a gateway there reads ca.crt of the trust ConfigMap %s itself" . (include "garam-connector.trustConfigMap" $)) -}}
{{- end -}}
{{- if not (has . $senders) -}}
{{- fail (printf "connector.tokenBroker.caNamespaces holds %s, where no connector.tokenBroker.senders gateway is" .) -}}
{{- end -}}
{{- $out = append $out . -}}
{{- end -}}
{{- end -}}
{{- $out | uniq | toJson -}}
{{- end -}}

{{/*
garam-connector.workloadProof is --workload-proof: how the connector proves its workload to garam at the
delegation exchange, kubernetes (a projected ServiceAccount token) or spiffe (a JWT-SVID).
*/}}
{{- define "garam-connector.workloadProof" -}}
{{- $method := .Values.connector.workloadIdentity.method | default "kubernetes" -}}
{{- if not (has $method (list "kubernetes" "spiffe")) -}}
{{- fail (printf "connector.workloadIdentity.method is %s, and must be kubernetes or spiffe" $method) -}}
{{- end -}}
{{- $method -}}
{{- end -}}

{{/*
garam-connector.workloadAudience is the audience of the projected ServiceAccount token: garam's token
endpoint, which a workload proof names (cluster-connection WID-5). Unset, it is the machine origin's.
*/}}
{{- define "garam-connector.workloadAudience" -}}
{{- $c := .Values.connector -}}
{{- if $c.workloadIdentity.audience -}}
{{- $c.workloadIdentity.audience -}}
{{- else if $c.garamMachine.origin -}}
{{- printf "%s/oauth/token" $c.garamMachine.origin -}}
{{- else -}}
{{- fail "connector.workloadIdentity.audience is required where garam is on and connector.garamMachine.origin is unset: it is garam's token endpoint" -}}
{{- end -}}
{{- end -}}

{{/*
garam-connector.workloadIdentityDir is where the workload proof is mounted.
*/}}
{{- define "garam-connector.workloadIdentityDir" -}}
{{- if eq (include "garam-connector.workloadProof" .) "spiffe" -}}
{{- .Values.connector.workloadIdentity.spiffe.mountPath -}}
{{- else -}}
/var/run/secrets/garam/workload-identity
{{- end -}}
{{- end -}}

{{/*
garam-connector.workloadProofFile is --workload-proof-file.
*/}}
{{- define "garam-connector.workloadProofFile" -}}
{{- if eq (include "garam-connector.workloadProof" .) "spiffe" -}}
{{- printf "%s/%s" .Values.connector.workloadIdentity.spiffe.mountPath .Values.connector.workloadIdentity.spiffe.tokenFile -}}
{{- else -}}
{{- include "garam-connector.workloadIdentityDir" . }}/token
{{- end -}}
{{- end -}}

{{/*
bodiesOn answers "true" where bots whose harness is adam run on Adam's body (bot ADR 0153): the images of
the body are given. It refuses a configuration that lacks what a body needs, and a namespace for the bodies
that holds anything else.
*/}}
{{- define "garam-connector.bodiesOn" -}}
{{- $w := .Values.workspaces -}}
{{- $sandbox := $w.agentSandbox -}}
{{- $bodies := $sandbox.bodies -}}
{{- if or .Values.images.adam .Values.images.bodyAdapter -}}
{{- if not (and .Values.images.adam .Values.images.bodyAdapter) -}}
{{- fail "images.adam and images.bodyAdapter are set together" -}}
{{- end -}}
{{- if not .Values.connector.enabled -}}
{{- fail "images.adam and images.bodyAdapter are set with the connector off" -}}
{{- end -}}
{{- if not (include "garam-connector.garamOn" .) -}}
{{- fail "bots on Adam need garam: set connector.garamURL and connector.garamRoot.configMap" -}}
{{- end -}}
{{- if not (include "garam-connector.toolProxyOn" .) -}}
{{- fail "bots on Adam need the chart's tool proxy: set toolProxy.enabled" -}}
{{- end -}}
{{- if not (and $w.namespace $sandbox.namespace $sandbox.nodeAPI.caConfigMap.name) -}}
{{- fail "bots on Adam need the agent-sandbox place with its node API: set workspaces.agentSandbox.namespace and workspaces.agentSandbox.nodeAPI.caConfigMap.name" -}}
{{- end -}}
{{- if not .Values.connector.tokenBroker.senders -}}
{{- fail "bots on Adam get their tokens at the egress gateway: set connector.tokenBroker.senders" -}}
{{- end -}}
{{- if not .Values.connector.tokenBroker.caNamespaces -}}
{{- fail "bots on Adam reach their tools through the egress gateway, which verifies the tool proxy by the roots the connector writes beside it: set connector.tokenBroker.caNamespaces to the gateway's namespace" -}}
{{- end -}}
{{- if not $bodies.namespace -}}
{{- fail "workspaces.agentSandbox.bodies.namespace is required where bots on Adam are on" -}}
{{- end -}}
{{- $taken := concat (include "garam-connector.watched" . | fromJsonArray) (list .Release.Namespace $w.namespace $sandbox.namespace .Values.toolProxy.namespace .Values.toolProxy.credentialsNamespace) -}}
{{- if has $bodies.namespace $taken -}}
{{- fail (printf "workspaces.agentSandbox.bodies.namespace %s is the release namespace, a watched one, the workspaces', the agent-sandbox place's, the tool proxy's or its credentials'" $bodies.namespace) -}}
{{- end -}}
{{- if not $bodies.routes -}}
{{- fail "workspaces.agentSandbox.bodies.routes names no model route" -}}
{{- end -}}
{{- if not (.Values.images.agents | default dict).adam -}}
{{- fail "bots on Adam need images.agents.adam: the workspace image of the engine bots move from (bot ADR 0153)" -}}
{{- end -}}
{{- if not (include "garam-connector.readModelProviders" .) -}}
{{- fail "bots on Adam read the ModelProviders: set connector.readModelProviders" -}}
{{- end -}}
{{- $providers := dict -}}
{{- $secrets := dict -}}
{{- range $bodies.routes -}}
{{- if not (and .modelProvider .secret .host) -}}
{{- fail "each of workspaces.agentSandbox.bodies.routes needs modelProvider, secret and host" -}}
{{- end -}}
{{- if not (regexMatch "^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$" .secret) -}}
{{- fail (printf "the model route of %s: secret %q is not a DNS label" .modelProvider .secret) -}}
{{- end -}}
{{- if not (regexMatch "^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?(\\.[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?)*:[1-9][0-9]{0,4}$" .host) -}}
{{- fail (printf "the model route of %s: host %q is not <host>:<port>" .modelProvider .host) -}}
{{- end -}}
{{- if gt (atoi (regexFind "[0-9]+$" .host)) 65535 -}}
{{- fail (printf "the model route of %s: the port of host %q is not from 1 to 65535" .modelProvider .host) -}}
{{- end -}}
{{- if .basePath -}}
{{- if or (gt (len .basePath) 1024) (not (regexMatch "^(/[A-Za-z0-9._~!&'*+,;=:-]+)+$" .basePath)) (regexMatch "/\\.\\.?(/|$)" .basePath) -}}
{{- fail (printf "the model route of %s: basePath %q is not a path that starts with /, does not end with one, and has no \".\" or \"..\" segment, query, fragment, @ or %%" .modelProvider .basePath) -}}
{{- end -}}
{{- end -}}
{{- if hasKey $providers .modelProvider -}}
{{- fail (printf "two model routes are of the ModelProvider %s" .modelProvider) -}}
{{- end -}}
{{- if hasKey $secrets .secret -}}
{{- fail (printf "two model routes name the Secret %s" .secret) -}}
{{- end -}}
{{- if not .models -}}
{{- fail (printf "the model route of %s lists no model" .modelProvider) -}}
{{- end -}}
{{- $route := . -}}
{{- range .models -}}
{{- if not .name -}}
{{- fail (printf "the model route of %s has a model without a name" $route.modelProvider) -}}
{{- end -}}
{{- if not (and (gt (int64 .windowTokens) 0) (gt (int64 .maxAnswerTokens) 0) (lt (int64 .maxAnswerTokens) (int64 .windowTokens))) -}}
{{- fail (printf "the model route of %s: each model needs windowTokens and maxAnswerTokens above 0, maxAnswerTokens below windowTokens" $route.modelProvider) -}}
{{- end -}}
{{- if and $route.maxTaskMicroUSD (not (and .price (gt (int64 .price.input) 0) (gt (int64 .price.output) 0))) -}}
{{- fail (printf "the model route of %s: with maxTaskMicroUSD each model needs price.input and price.output" $route.modelProvider) -}}
{{- end -}}
{{- end -}}
{{- $_ := set $providers .modelProvider true -}}
{{- $_ := set $secrets .secret true -}}
{{- end -}}
true
{{- else if or $bodies.namespace $bodies.routes -}}
{{- fail "workspaces.agentSandbox.bodies is set without images.adam and images.bodyAdapter" -}}
{{- end -}}
{{- end -}}

{{/*
routePolicy is the name of the EgressPolicy of the model route of the ModelProvider named by the argument. A
changed key keeps it, so that a body made before keeps its door.
*/}}
{{- define "garam-connector.routePolicy" -}}
model-{{ sha256sum . | trunc 12 }}
{{- end -}}

{{/*
bodiesPolicy is the text of the bodies' admission policy with every name filled in but its hash, byte for
byte as bodyworkspace.RenderPolicy fills it before it takes the hash. files/admission-policy.yaml is a link
to the one text, pkg/bodyworkspace's.
*/}}
{{- define "garam-connector.bodiesPolicy" -}}
{{- $sandbox := .Values.workspaces.agentSandbox -}}
{{- $routes := dict -}}
{{- range $sandbox.bodies.routes -}}
{{- $_ := set $routes .secret (include "garam-connector.routePolicy" .modelProvider) -}}
{{- end -}}
{{- $text := required "the chart lacks files/admission-policy.yaml" (.Files.Get "files/admission-policy.yaml") | replace "$(ROUTES)" (toJson $routes) -}}
{{- $values := dict
  "$(NAME)" (printf "%s.%s-bodies" .Release.Namespace .Release.Name)
  "$(CONNECTOR)" (printf "system:serviceaccount:%s:%s-connector" .Release.Namespace .Release.Name)
  "$(BODIES)" $sandbox.bodies.namespace
  "$(SANDBOXES)" $sandbox.namespace
  "$(PREFIX)" (printf "w%s-" (printf "%s/%s" .Release.Namespace .Release.Name | sha256sum | trunc 12))
  "$(AUDIENCE)" (required "workspaces.agentSandbox.nodeAPI.audience is required where the node API is on" $sandbox.nodeAPI.audience)
  "$(ADAM_IMAGE)" (include "garam-connector.image" (dict "name" "adam" "ref" .Values.images.adam))
  "$(ADAPTER_IMAGE)" (include "garam-connector.image" (dict "name" "bodyAdapter" "ref" .Values.images.bodyAdapter)) -}}
{{- range $token, $value := $values -}}
{{- if not (regexMatch "^[A-Za-z0-9][-A-Za-z0-9._:/@]*$" $value) -}}
{{- fail (printf "the bodies' admission policy's %s is %q" $token $value) -}}
{{- end -}}
{{- $text = replace $token $value $text -}}
{{- end -}}
{{- $text -}}
{{- end -}}
