//go:build e2e

package connector

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const apiVersion = "bot.garam.sh/v1alpha1"

// botStatus is what `garam-bot status` prints: the status file of docs/architecture/runtime.md.
type botStatus struct {
	State string `json:"state"`
	Token *struct {
		ObtainedAt string `json:"obtainedAt"`
		Stale      bool   `json:"stale"`
	} `json:"token"`
	Workspace *struct {
		Phase           string `json:"phase"`
		TokensWrittenAt string `json:"tokensWrittenAt"`
	} `json:"workspace"`
	Session *struct {
		State     string `json:"state"`
		Reason    string `json:"reason"`
		Completed int    `json:"completed"`
		Failed    int    `json:"failed"`
		LastTask  *struct {
			ID      string `json:"id"`
			Outcome string `json:"outcome"`
		} `json:"lastTask"`
	} `json:"session"`
}

func botSpec(name string) map[string]any {
	return map[string]any{
		"apiVersion": apiVersion, "kind": kindBot,
		"metadata": map[string]any{"namespace": botsNS, "name": name},
		"spec": map[string]any{
			"persona": map[string]any{"role": "End-to-end tester"},
			// It reaches its model through the stub issuer's route, a paid key (interface 1 ACCT-2).
			"agent":      map[string]any{"harness": harness, "paidKeys": true},
			"workspaces": []any{map[string]any{"name": "main", "template": map[string]any{"lifetime": kindBot}}},
		},
	}
}

// running reports the Bot's StatefulSet of one Ready and its Running condition True.
func (e *environment) running(name string) func() error {
	return func() error {
		ready, err := e.kubectl("-n", botsNS, "get", "statefulset", name, "-o", "jsonpath={.status.readyReplicas}")
		if err != nil || strings.TrimSpace(ready) != "1" {
			return fmt.Errorf("the StatefulSet %s has %q ready replicas, err %v", name, ready, err)
		}
		cond, err := e.kubectl("-n", botsNS, "get", "bot", name, "-o",
			`jsonpath={.status.conditions[?(@.type=="Running")].status}`)
		if err != nil || strings.TrimSpace(cond) != "True" {
			return fmt.Errorf("the Bot %s has Running %q, err %v", name, cond, err)
		}
		return nil
	}
}

// available is the status and the reason of the Bot's Available condition.
func (e *environment) available(name string) (string, error) {
	out, err := e.kubectl("-n", botsNS, "get", "bot", name, "-o",
		`jsonpath={range .status.conditions[?(@.type=="Available")]}{.status} {.reason}{end}`)
	return strings.TrimSpace(out), err
}

func (e *environment) status(name string) (botStatus, error) {
	var s botStatus
	out, err := e.kubectl("-n", botsNS, "exec", name+"-0", "--", "/garam-bot", "status")
	if err != nil {
		return s, err
	}
	// kubectl prints a note on stderr where the container is not the only one; the JSON starts at the brace.
	return s, json.Unmarshal([]byte(out[strings.Index(out, "{"):]), &s)
}

var _ = Describe("the connector chart on kind, against the reference server", Ordered, func() {
	It("is connected: the record's lastContactAt is under a minute old", func() {
		eventually(3*time.Minute, func() error {
			report, out, err := env.latestReport()
			if err != nil || report.LastContactAt == nil {
				return fmt.Errorf("no contact yet: %v %s", err, out)
			}
			at, err := time.Parse(time.RFC3339Nano, *report.LastContactAt)
			if err != nil {
				return err
			}
			if age := time.Since(at); age > time.Minute {
				return fmt.Errorf("the last contact is %s old", age)
			}
			return nil
		}).Should(Succeed())
	})

	It("shows a garam-declared Bot as garam-owned, with its StatefulSet of one Ready and status Running", func() {
		// A credential issued in the 30 seconds after a connector's first start is refused until the kubelet
		// replaces it, about 8 minutes in (ADR 0131), so the Bot is declared after them.
		time.Sleep(time.Until(env.installedAt.Add(35 * time.Second)))
		env.declare("decl-garam-bot", botSpec("garam-bot-one"))
		eventually(3*time.Minute, func() error {
			report, _, err := env.latestReport()
			if err != nil || report.Report == nil {
				return fmt.Errorf("no report yet: %v", err)
			}
			for _, o := range report.Report.Objects {
				if o.Kind == "Bot" && o.Name == "garam-bot-one" && o.Namespace == botsNS && o.Owner == "garam" {
					return nil
				}
			}
			return fmt.Errorf("the report holds no garam-owned Bot garam-bot-one")
		}).Should(Succeed())
		eventually(5*time.Minute, env.running("garam-bot-one")).Should(Succeed())
	})

	It("shows a Bot applied by kubectl in garam as cluster-owned within a minute", func() {
		manifest := `apiVersion: bot.garam.sh/v1alpha1
kind: Bot
metadata: {name: crd-bot, namespace: bots}
spec:
  persona: {role: End-to-end tester}
  agent: {harness: claude-code}
  workspaces:
    - name: main
      template: {lifetime: Bot}
`
		_, err := env.kubectlIn(manifest, "apply", "-f", "-")
		Expect(err).NotTo(HaveOccurred())
		eventually(time.Minute, func() error {
			report, _, err := env.latestReport()
			if err != nil || report.Report == nil {
				return fmt.Errorf("no report yet: %v", err)
			}
			for _, o := range report.Report.Objects {
				if o.Kind == "Bot" && o.Name == "crd-bot" && o.Namespace == botsNS && o.Owner == "cluster" {
					return nil
				}
			}
			return fmt.Errorf("the report holds no cluster-owned Bot crd-bot")
		}).Should(Succeed())
		By("running no process for it, and saying so on it")
		eventually(time.Minute, func() error {
			reason, err := env.kubectl("-n", botsNS, "get", "bot", "crd-bot", "-o",
				`jsonpath={.status.conditions[?(@.type=="Available")].reason}`)
			if err != nil || strings.TrimSpace(reason) != "NotFromGaram" {
				return fmt.Errorf("the Bot crd-bot has Available reason %q, err %v", reason, err)
			}
			return nil
		}).Should(Succeed())
		_, err = env.kubectl("-n", botsNS, "get", "statefulset", "crd-bot")
		Expect(err).To(HaveOccurred(), "garam did not declare it, so it has no process")
	})

	It("runs a Bot's whole path: its workspace, its tokens, the adapter, and one message from its inbox", func() {
		By("acquiring the workspace and writing the tokens")
		eventually(5*time.Minute, func() error {
			s, err := env.status("garam-bot-one")
			if err != nil {
				return err
			}
			if s.Workspace == nil || s.Workspace.Phase != "running" || s.Workspace.TokensWrittenAt == "" {
				return fmt.Errorf("the workspace is not running with tokens written: %+v", s.Workspace)
			}
			return nil
		}).Should(Succeed())
		By("saying on the Bot that it can take a message")
		eventually(2*time.Minute, func() error {
			held, err := env.available("garam-bot-one")
			if err != nil || held != "True Available" {
				return fmt.Errorf("the Bot garam-bot-one has Available %q, err %v", held, err)
			}
			return nil
		}).Should(Succeed())
		pods := env.mustKubectl("-n", workspacesNS, "get", "pods", "-o", "name")
		Expect(strings.TrimSpace(pods)).NotTo(BeEmpty(), "the Pod provider made no workspace Pod")

		By("giving the inbox one message")
		_, err := env.kubectlIn("say that the task is done",
			"-n", botsNS, "exec", "-i", "garam-bot-one-0", "--", "/garam-bot", "send", "task-1")
		Expect(err).NotTo(HaveOccurred())

		By("reading session.completed")
		eventually(5*time.Minute, func() error {
			s, err := env.status("garam-bot-one")
			if err != nil {
				return err
			}
			if s.Session == nil || s.Session.Completed < 1 || s.Session.LastTask == nil {
				return fmt.Errorf("no task has completed: %+v", s.Session)
			}
			if s.Session.LastTask.ID != "task-1" || s.Session.LastTask.Outcome != "completed" {
				return fmt.Errorf("the last task is %+v", s.Session.LastTask)
			}
			return nil
		}).Should(Succeed())

		By("reaching the gateway with the connector's model token")
		seen, err := sh(env.root, nil, "", "docker", "exec", env.gwName(), "wget", "-qO-", "http://127.0.0.1:8080/seen")
		Expect(err).NotTo(HaveOccurred())
		Expect(seen).To(ContainSubstring("e2e-stub-model-token"))
	})

	It("says on a Bot whose workspace no node has room for that it is queued, "+
		"and repeats nothing of the scheduler", func() {
		bot := botSpec("no-room-bot")
		bot["spec"].(map[string]any)["workspaces"] = []any{map[string]any{"name": "main",
			"template": map[string]any{"lifetime": kindBot, "resources": map[string]any{"cpu": "4000"}}}}
		env.declare("decl-no-room", bot)
		eventually(5*time.Minute, func() error {
			held, err := env.available("no-room-bot")
			if err != nil || held != "False Queued" {
				return fmt.Errorf("the Bot no-room-bot has Available %q, err %v", held, err)
			}
			return nil
		}).Should(Succeed())
		message := env.mustKubectl("-n", botsNS, "get", "bot", "no-room-bot", "-o",
			`jsonpath={.status.conditions[?(@.type=="Available")].message}`)
		Expect(message).NotTo(MatchRegexp("[0-9]"))
		Expect(message).NotTo(ContainSubstring("node"))
		_, err := env.fixture("", "tombstone", "decl-no-room")
		Expect(err).NotTo(HaveOccurred())
	})

	It("keeps a Bot running with the connector scaled to zero", func() {
		env.mustKubectl("-n", releaseNS, "scale", "deployment", releaseName+"-connector", "--replicas=0")
		env.mustKubectl("-n", releaseNS, "wait", "--for=delete", "pod",
			"-l", "app.kubernetes.io/name=connector", "--timeout=2m")
		Consistently(env.running("garam-bot-one")).WithTimeout(time.Minute).WithPolling(10 * time.Second).Should(Succeed())
		env.mustKubectl("-n", releaseNS, "scale", "deployment", releaseName+"-connector", "--replicas=1")
		env.mustKubectl("-n", releaseNS, "rollout", "status", "deployment", releaseName+"-connector", "--timeout=3m")
	})

	// The specs above run the Bot on its inbox, where it holds no token of garam's: only a Bot of garam's
	// controller binding does (ADR 0113), and it reads its mailbox in place of its inbox. The reference
	// server holds no mailbox, so what is read here is the token alone.
	It("gives a garam-declared Bot its garam token through the connector's exchange, "+
		"once the chart names garam's machine listener", func() {
		env.setMachineListener()
		eventually(5*time.Minute, func() error {
			s, err := env.status("garam-bot-one")
			if err != nil {
				return err
			}
			if s.Token == nil || s.Token.ObtainedAt == "" || s.Token.Stale {
				return fmt.Errorf("the Bot holds no garam token: %+v", s.Token)
			}
			return nil
		}).Should(Succeed())
	})

	It("deletes a garam-declared Bot by its tombstone, "+
		"and answers a conflict where a declaration takes a cluster-owned Bot's name", func() {
		By("answering conflict")
		env.declare("decl-conflict", botSpec("crd-bot"))
		eventually(3*time.Minute, func() error {
			report, _, err := env.latestReport()
			if err != nil || report.Report == nil {
				return fmt.Errorf("no report yet: %v", err)
			}
			for _, d := range report.Report.Declarations {
				if d.ID == "decl-conflict" && d.Outcome == "conflict" {
					return nil
				}
			}
			return fmt.Errorf("no conflict outcome for decl-conflict yet")
		}).Should(Succeed())
		owner := env.mustKubectl("-n", botsNS, "get", "bot", "crd-bot", "-o", "jsonpath={.spec.persona.role}")
		Expect(strings.TrimSpace(owner)).To(Equal("End-to-end tester"),
			"the cluster-owned Bot was changed by the declaration")

		By("deleting by tombstone")
		_, err := env.fixture("", "tombstone", "decl-garam-bot")
		Expect(err).NotTo(HaveOccurred())
		eventually(3*time.Minute, func() error {
			_, err := env.kubectl("-n", botsNS, "get", "bot", "garam-bot-one")
			if err == nil {
				return fmt.Errorf("the Bot garam-bot-one still exists")
			}
			return nil
		}).Should(Succeed())
	})
})
