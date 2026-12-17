# garam's connectors

The module `connector/` holds garam's connectors (ADR-0196). Its one
program is the default cluster's connector, `cmd/default`. garam ships
no connector of a PC: a PC is not a place garam places an
organization's bots on, and the host connector that did so was removed
(ADR-0331, #3017). The cluster's connector is garam-bot's,
`bot/operator/cmd/connector`.

## Default cluster connector

`connector/cmd/default` is the one connector garam runs for every
organization's default-cluster instance (ADR-0246 decision 3). It is
built with `go build ./cmd/default` from `connector/` and has no
package. It holds an identity for each instance, reads each one's
declarations and reports on them. It applies each organization's
declarations in a namespace of its own, `org-<organization id>`
(`grn:acme` is `org-acme`), under a plan's quota, through the cluster's
API with the service account of the pod it runs in. It must run in the
cluster it applies to; its account may write the declared kinds, list
them, and make namespaces, `ResourceQuota` objects and each namespace's
claim, the Lease `garam-connector-claim` (get and create).

Settings, read from the environment:

- `GARAM_CONNECTOR_SERVER_URL`: garam's machine endpoint, an https
  URL with no trailing slash, kept as spelled.
- `GARAM_CONNECTOR_SERVER_CA_FILE`: the root garam's certificate chains
  to, a PEM bundle that may hold the old and the new root across a
  rotation (ADR-0199). Empty trusts the system's roots. garam.sh's
  machine endpoint presents a certificate that chains to garam's own
  server root, not to a system root, so a deployment of it names that
  root here: the certificate at
  `kubernetes/components/garam-connector/garam-root.yaml` in
  `garamsh/aurora`, the ConfigMap `garam-server-root-ca`, key `ca.crt`.
- `GARAM_CONNECTOR_STATE_DIR` (or systemd's `STATE_DIRECTORY`): an
  absolute path the state file is kept in.
- `GARAM_CONNECTOR_OPERATOR`: the GRN of the operator the deployment
  registered as the default cluster's (`garam default-cluster
  operator`).
- `GARAM_CONNECTOR_OPERATOR_KEY_FILE`: that operator's private key, a
  PKCS#8 PEM file only the connector's account reads (0600). It is the
  operator's own key and the connector never rotates it.
- `GARAM_CONNECTOR_OPERATOR_TOKEN_URL`: where the operator exchanges
  its client assertion; `<server URL>/oauth/token` where absent.

- `GARAM_CONNECTOR_MANAGER_RELEASE`: the release of the connector chart
  whose manager hosts the default cluster's bots, as
  `<release-namespace>/<release-name>`, installed with
  `manager.machines.organizationNamespaces=true`. Each organization's
  namespace is claimed for it (ADR-0313). Required.

- `GARAM_CONNECTOR_LIMITS_FILE`: the absolute path of the plans file,
  JSON. No plan number is in code (ADR-0247 decision 1):

  ```json
  {
    "workspaceProvider": "mvmd",
    "defaultPlan": "free",
    "plans": {
      "free": {"concurrentBots": 1, "cpu": "1", "memory": "2Gi", "disk": "10Gi"},
      "pro":  {"concurrentBots": 3, "cpu": "1", "memory": "2Gi", "disk": "20Gi"},
      "team": {"concurrentBots": 10, "cpu": "2", "memory": "4Gi", "disk": "20Gi"}
    },
    "organizations": {"grn:acme": "team"}
  }
  ```

  `workspaceProvider` is the provider whose machine hosts each bot's
  process. A plan gives the concurrent bots an organization may hold and
  the size of one bot's machine. `defaultPlan` is the plan of an
  organization `organizations` does not name. The values above are the
  first defaults of ADR-0247, shown as an example. The file is read at
  start; a change takes a restart.

Behaviour:

- It lists the instances in pages after a kept cursor, every ten
  minutes, and registers a key for each it holds none for with a
  registration token the operator route answers. A listing that reads
  from the first page to the last also stops serving an instance the
  list no longer names.
- It long-polls each instance's declarations after that instance's own
  kept cursor, and sends each instance's report under its own
  identity, within seconds of a change and at least every four minutes.
  A cursor garam expired makes it read the full set and take back what
  the set lacks.
- Each key is rotated every 30 days. An
  instance whose key garam withdrew is dropped and the others keep
  running, and it is not registered again while the list names it; a
  listing that no longer names it forgets the withdrawal; one refused registration leaves the others served.
- The state file `default-cluster.json` in the state directory holds
  each instance's key, record, cursor and outcomes, and the listing
  cursor, and the withdrawn instances. It writes the file only when a
  cursor, an outcome or a key changed. It is 0600 in a 0700 directory, and the connector refuses
  to start over a file another account may read.

Applying, for each declaration of an instance:

- The namespace is made on the first declaration, and holds one
  `ResourceQuota`, `garam-bots`, with `count/bots.bot.garam.sh` at the
  plan's `concurrentBots` and `requests.storage` at that number times the
  plan's `disk`. The namespace carries the organization's GRN in the
  annotation `garam.sh/organization`; a namespace of that name another
  organization holds is reported `conflict`. Before its quota and any
  object, the namespace is claimed for the manager's release with the
  Lease `garam-connector-claim`, so the manager hosts its bots with no
  restart (ADR-0313); a claim already naming that release is kept, and
  one naming another release is never changed and the declaration is
  reported `conflict`.
- Each applied Bot carries its plan's machine size in the annotations
  `bot.garam.sh/machine-cpu`, `bot.garam.sh/machine-memory` and
  `bot.garam.sh/machine-disk`, written after the declaration so it cannot
  ask for more; the manager's machine-hosting mode reads them
  (ADR-0283).
- A declaration naming another namespace than the instance's is
  `conflict`, and nothing is read or written for it. One that breaks
  interface 1 is `invalid`.
- `refused`, with the reason in the message, is a declaration the place
  will not carry: a `BotPool` or a Bot naming a pool (a pod does not run a
  user's code), a `WorkspaceClass` of another provider than
  `workspaceProvider`, and a Bot past the plan's cap, which also carries
  interface 4's `reason` `concurrentBotCap` (release 0.7.0) so garam tells
  the organization (garam#2744). The connector counts
  the namespace's Bots first, and the quota refuses the object alone where
  that count is wrong.
- The connector does not make a machine: the manager's Workspace
  controller makes one mvmd machine for each Bot it finds.
- The report is `apply`, names the namespace and carries the objects the
  instance applied. A delete takes back the objects of that declaration id
  in the instance's namespace and no other.
- The cluster's cap of 6 concurrent machines and its queue are not
  built here (clusters.md lists their issues).
