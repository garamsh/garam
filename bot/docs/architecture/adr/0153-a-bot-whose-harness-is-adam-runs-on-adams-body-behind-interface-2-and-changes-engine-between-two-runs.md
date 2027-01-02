# ADR 0153: A bot whose harness is `adam` runs on Adam's body behind interface 2, and changes engine between two runs

> Status: accepted; decisions 3, 8, 10 and 13 amended by ADR 0160, not built
> Date: 2027-01-01

Decided for garamsh/garam#4072. Built and off by default; §How it is built says what has passed.

## Context

- Every engine so far is a program inside one workspace, and the bot's process speaks interface 2 with an adapter there. Adam (garamsh/adam, read at `2daa98298f10966b1960ac3e0c5716a2d32e1666`) is a body: a Pod with a container for its core, one for its launcher and one for each plugin, which works on a computer outside it and is spoken to by its Body contract.
- One bot at a time is to move to it by a setting and back by the same one. What it has in hand ends where it began, and nothing is lost or done twice.
- An engine's name is open (garam ADR-0445), and a place refuses a name it has no image for (ADR 0140).
- An adapter knows a task it was given before by its name. Another engine does not, so a turn that comes again after a change would be done twice.
- garam hands a turn out until it is answered, or until the poll after it acknowledges one that got no answer (garamsh/garam-server at `0884613b0273e659347076f413677fe57ccd1a62`, ADR 0486). It hands one out three times at most, 30 seconds apart at least where another process had it, the oldest first, and each time under a new `run`.

## Decision

### Where it is set

1. **The setting is the bot's `agent.harness`, `adam`.** The declaration, garam's API and this project's interfaces keep their shape.
2. **A place runs it only where its administrator gave the connector the images of the body**, off by default. It needs garam, the tool proxy, and the agent-sandbox place with its node API and its gateway's sockets for containers. Without them the name is refused `unsupported`, as any unknown harness is today, and nothing else differs. A bot whose workspace is at another place is refused so too, also while its process still runs on the engine before. A bot that declares no workspace runs no engine at all, and its `Running` condition says that `adam` is unsupported for it.

### The three parts

3. **The bot's process keeps its one driver. An adapter in the body's Pod speaks interface 2 to it and the Body contract to the core**, as the ACP bridge does for its engines (ADR 0048).
   - A task is one `Say`, whose key is the task's name, so a task given again is the same input. The task ends with the text that answers that input. A stop is a `Cancel`.
   - The core takes a spec before its plugins have joined their units, and a brain asked meanwhile is offered no tool of theirs. Before a `Say`, the adapter waits until the core's status has a registered unit for the part it says its answers by and for every connection of the spec, the computer's with a reachable device, for 30 seconds at most. Without the first of these the task fails and the brain is told nothing, since no answer would arrive. Without the computer the task fails and the brain is told nothing. Without a tool server the task goes on and a `notice` names it. Later tasks do not wait for that one until it is registered again, which a second `notice` says; a new session starts anew.
   - The adapter asks the core for its status every 5 seconds and reports a body that hangs as failed, so the connector makes the Pod again and keeps the body's volume.
   - It refuses a session that asks for what Adam has not: a confined bot (ADR 0115), the configuration files of another harness, a model for each task.
   - It is held to interface 2's release 0.22.0, which garamsh/garam#4069 brings. It names a task's cause of failure, `credentialRefused`, `balanceEmpty` or `usageLimit`, where the body's report says which, and never from the words. The brain's report of a stop is a `notice`.
4. **The bot's workspace is Adam's computer.** It stays the same Sandbox, with its files, its services and its plugins, and its `EgressPolicy` without the route to the model.
   - `--agent-image` names for `adam` the image of the engine bots move from. A Sandbox with no data volume loses its files where its image changes (ADR 0103), so a move changes none, and the files are there after it in either direction.
   - The adapter that is the first process of that image is given no token, so it serves nobody. The provider deletes the token files of the engine before from the computer as it makes the body, and makes none without that. It then has the program of decision 12 end what that engine left running, and makes no body beside a computer whose program cannot: the computer has to be made anew.
5. **A new provider of interface 3 makes the body's Pod beside that Sandbox.** It hands every call about the workspace to the agent-sandbox provider, and takes the dial and the token files to the adapter.
   - It writes the spec from the declaration and the place's configuration. The adapter adds the bot's instructions and model, and configures the core.
   - The Pods are in a namespace of their own, at the Pod Security level `restricted`, under a network policy of the chart that lets no traffic of any Pod there in or out, whatever its labels. The dial and the token files go through `exec` in the `adapter` container.
   - The chart refuses a namespace for the bodies that is also the release's, a watched one, the workspaces', the Sandboxes', the tool proxy's or that of its credentials.
6. **The body's token for its computer is of an identity of the body's own**, a ServiceAccount in the bodies' namespace. A Role in the Sandboxes' namespace gives it the node API's `exec` and file calls on that one Sandbox. The connector asks for its tokens, each of 10 minutes and for the node API's audience.
   - **The connector holds the right to make tokens in the bodies' namespace alone**, and makes no identity in the Sandboxes' namespace. The names are made at runtime, so RBAC cannot list them.
   - **Where the node API asks a decision server** (mica ADR 0125) a Role narrows nothing. The place is off there, unless the administrator keeps the same rule at that server.
   - **The connector's rights in the bodies' namespace** are to make and delete Pods, volume claims, ServiceAccounts and their tokens, and `EgressPolicy` objects, to change those policies, and `exec`. It has none on Secrets, network policies, `pods/ephemeralcontainers`, `pods/attach`, `pods/portforward`, or any kind that makes Pods by a controller.
   - **An admission policy of the chart says what the connector may make in that namespace, and which Roles in the Sandboxes', and refuses all else** (`ValidatingAdmissionPolicy`, which is no webhook).
     - **Form.** It is rendered only where bodies are on, with the release's name in its own. It binds the requests of this connector's ServiceAccount alone, with `failurePolicy: Fail` and `Deny`. It reads create, update, patch and delete, and `CONNECT` on `pods/exec`, and refuses `pods/ephemeralcontainers` as well, since MICA cannot keep a container added later from a socket. A cluster without this API makes the chart stop and say why.
     - **A Pod** has the containers of decision 8 and no init or ephemeral one. Each has its image by digest, its `command`, its mounts and the names of its variables as the chart lists them, and no `args`, probe, `lifecycle` or reference in its environment. Each plugin's container has a user of its own. The volumes are the body's claim, `emptyDir`, one Secret and the gateway's sockets. Process namespaces are not shared, `hostUsers` is false, and no token of a ServiceAccount is mounted.
     - **Who has what in a Pod.** The Secret is in `brain` alone. A socket is an inline CSI volume of the driver `gateway-socket.sandbox.garam.sh`, read-only, whose one attribute is `egressPolicy`, with no `nodePublishSecretRef`. Exactly one container mounts it, once, at `/run/sandbox/gateway` and with no `subPath`. The brain's names the policy of the Secret's route, and every other the policy of its own body and container. So the Pod alone shows all that is checked.
     - **The `EgressPolicy` of a model route** is the chart's. The connector names it and may not make, change or delete it.
     - **Rights.** A Role names one Sandbox, with `create` on `exec` and `get` and `update` on files. A RoleBinding binds the Role of its own name, never a ClusterRole, to the one ServiceAccount of that name. Only these names may be deleted. A token is for a body's ServiceAccount, the node API's audience alone and 10 minutes at most, and never for `default`.
     - **`exec`** is into the container `adapter`, named in the request.
     - **No body before the policy.** Helm may make the rights first, or start the connector while an earlier policy of the same name still stands. So each time the connector makes a body it first sends a dry run of a Pod that breaks one rule of the policy and nothing else.
       - The policy is there only where the answer is a 422 whose cause names this policy and its binding, with a message that holds the hash of the policy's text as the chart wrote it. The connector is given that hash.
       - Any other answer says nothing of the policy, as of a quota, Pod Security or a missing right. Then no body is made, and the workspace's status says why.

### Secrets

7. **The one secret whose value is in the body's Pod is the model's key, in the `brain` container alone.** Interface 2's own token, which opens the adapter and nothing else, is in the adapter's as at any workspace. Every other container that reaches something holds a placeholder. The node's egress gateway puts the value in, as it does for a workspace today (ADR 0108).
   - **The brain holds the key** as Adam's ADR 0015 decides it, on its condition that nothing the model can ask for reads the brain's process or files. The condition holds here: the model's commands and files are on the computer, which is another Pod in another namespace, and no brain has a tool of its own that runs commands or reads files.
   - **The administrator puts the key into the bodies' namespace** as a Secret, and gives the chart a list of model routes: for each the `ModelProvider`, the Secret's name, the API's host and, where the API is below a path of the host, that base path. The namespace holds no other Secret.
   - **The brain's door opens that host and nothing else.** The chart makes one `EgressPolicy` for each route, with no connection and no `internet`, and the admission policy holds the Secret and the door to one route. So a wrong address in the spec reaches nothing. The brain's TLS ends at the model's API, so the gateway sees no key.
   - **Who can read that Secret:** the cluster's administrator, whoever they let read it or make Pods there, and the node a body runs on. A body has the Secret of its own bot's route and sees no other. Bots on one route have one key, as at the gateway today.
   - **A key is changed by a Secret of another name**, since the connector cannot see a change within one. It makes each body of the route anew when no way is open. Until then the brain holds the key it started with, so a key that leaked is ended at the model's provider.
     - The order is: make the new Secret, upgrade the chart, and delete the old Secret once every body of before is replaced.
     - At the first installation the key is put in after the connector has said that it found the policy.
   - **The brain keeps to the models of the bot's `ModelProvider`**, which the connector writes into the spec. It refuses another before a request, and turns on no tool that runs at the model's provider. The gateway keeps both today.
   - **Money has no limit at the gateway today** (garamsh/sluice at `dca580c5ad3c0253c92b81d16e30417d037c5f19`, ADR 0021). A body has one for each task, which the brain keeps, where the administrator gives it with the prices. A limit for each key is the model provider's, as today.
   - **Each container that has a door has a gateway socket of its own**, in it alone, with an `EgressPolicy` of its own. The policy names the address the container calls, in its connection and among its `hosts`, an IP address with its port, which MICA takes from v0.5.0-dev.2. It is MICA's, by a volume that names the policy (garamsh/mica ADR 0261). Where only some nodes have MICA, the administrator gives the connector a `nodeSelector` for the bodies. The bodies are deleted before the sockets are turned off.
   - **The gateway verifies the tool proxy by the proxy's own roots.** It puts a tool's token in, so it makes the TLS connection to the proxy, whose certificate no public root signs. The connector writes the proxy's published roots, as `tool-proxy-ca.crt`, into the ConfigMap it already writes its own roots to in the gateway's namespace, and follows them without a restart. Roots it cannot read, or finds empty, change nothing. The chart refuses bodies that name no such namespace.
   - **A token that changes is asked for and never handed over in advance.** The gateway asks the connector's token broker, which is told the `container`, its Pod's uid and its name, in place of a Sandbox. It answers by the connector's own record of the Pod it made, only what that record gives the container, and refuses where there is none. It answers the gateway of that Pod's node alone, which the review of the gateway's own token names, so what one node's gateway holds opens no body of another node. A connector that starts again builds the record anew from the Pods, by their uid. A Pod made again under the same name is another.
8. **What each part sees and can do:**

   | Part | Sees | Can do |
   |---|---|---|
   | `core` | the body's folder: the spec, the conversation, the journal | tell each plugin what to do; no network |
   | `launcher` | the body's folder, each plugin's start socket | start and end plugins; no network |
   | `adapter` (new) | the body's folder; what the bot's process says to it; the placeholder of the computer's token; the token interface 2 is opened with, which opens nothing else | every call of the Body contract; reach the node API, for this one Sandbox, to end its processes |
   | `brain` | the instructions, the conversation, the model's key | reach the one address of the bot's model |
   | `answers`, Adam's part for the host | the texts the brain says to the bot's process | take a text; no network, so it has no gateway socket |
   | `computer` connection | the commands and their output, the placeholder of the computer's token | reach the node API, for this one Sandbox |
   | `tools` connection, one for each server | that server's calls and answers, its placeholder | reach that server at the tool proxy |
   | the computer (the workspace) | the bot's files, the placeholders of its services | what the bot's `EgressPolicy` opens, as today |
   | the bot's process | turns, answers, steps; its own token for garam, as today | speak interface 2 through the connector; it has no address of the body |
   | the connector | the tokens it issues; the name of the model key's Secret and never its value | make and delete the Sandbox, and in the bodies' namespace what decision 6 lets through |
   | the node's gateway | the values of tokens; of the brain, the address it calls | put a value in for the box and the destination it is bound to |

   - `core`, `launcher` and `adapter` share a user and the body's folder, and are our programs. No plugin mounts that folder.
   - The adapter may change the spec. That gives it no destination and no key, since neither is the spec's to give.
   - The model's key is in no other container, and in no environment variable, command line, log, error, event, record or saved state.
   - **What the model has run cannot reach the key.** The command runs in the computer, a virtual machine and a Pod of another namespace. The bodies' namespace lets no traffic in, the gateway opens the computer no address of a body, and nothing in a body mounts a folder of the computer. What comes back is the answer of a call, read by the `computer` container, which has no key and no way into `brain`.

### What must hold as it does today

9. **Asking a person** stays garam's tool, served by the connector. The bot asks through the `tools` connection of `hub`, by the way of its run.
10. **What came from outside** is still marked by garam, by the run (garam ADR-0450, ADR-0481), and the core changes nothing of it. A turn is a person's input, with a quoted message behind its marks (ADR 0148). What a tool, a command or a file says is of an untrusted source to Adam.
11. **A run's tokens** (ADR 0149). The bot's process opens and ends a way for each run as before.
    - At a body, WAY-1 and TOK-1 answer placeholders in place of tokens, so what is written into the Pod opens nothing.
    - The broker issues a tool's token only while the bot has an open way, for that way and its run, and a gateway keeps it as ADR 0149 decision 17 says: until it is told to drop it, and a minute at most, or ten seconds where it has no stream to the connector. `bodytoken` records each container's `workspace.id` that took one, so the word to drop it goes to each, and the next way waits for each answer, 40 seconds at most.
12. **A run's processes** (ADR 0149). When a task has ended the session reads `ending`. The adapter always halts the body, since a command that ends later would otherwise start a step of the brain in the next run. It has a program of ours in the computer end every process there but the computer's first, and lets the body go on. A body keeps a halt over a restart, so an adapter that finds this halt of its own still in force before a turn, as after it ended between halting and resuming, does the rest first; a halt of any other reason stays. The computer's first process collects the ended ones that are left to it, since Adam counts a command whose supervisor is not collected as running. It reads `idle` once that program says that none is left and the core's status is `idle`. The next task waits 30 seconds at most for that, then fails with the brain told nothing, while the adapter keeps trying.
    - Where it cannot say so for five minutes, the connector stops the computer and starts it again, which ends them all and keeps the files as any stop does.
13. **One body talks in one conversation at a time**, since Adam has one for each brain. The adapter takes the conversation of its first turn, and after it has forgotten that one, of the next turn. It gives the core no turn of another conversation and no work that a task, a bot or a time started, so the brain is not given what another person said. The computer's files still hold what an engine before wrote there, as ADR 0110 §Consequences says.
    - The bot's process gives a body only what a person wrote in the chat. It ends with a line that says why a turn garam marks with another kind, or as from outside.
    - It writes the conversation's name on the body's volume before the first `Say`. Where that is missing and the brain has a record, it takes no turn.
    - It ends such a task `failed` with a line that says why. The task at garam stays open: only the bot's tool finishes one, and no tool was called.
    - **What a body of Adam's Body contract as of v0.1.0 remembered is not carried over.** Adam's core refuses to start on a volume that holds such a body, says why in its log and leaves the volume as it is. Its bot has a new body after it was moved to another engine and back, which deletes the volume (decision 17).
    - **Deleting the chat has the body forget the conversation**, by the Body contract's `Forget` (Adam v0.1.0), and the connector does not make the body anew. Adam deletes the brain's state, inputs and actions and what its events held of them; the computer's files stay. `forget` of any other conversation does nothing.
    - A call of `Forget` deletes nothing that came after its first, so the adapter writes the call's key on the body's volume before it calls, and takes a new key after a turn. While a unit of the body still keeps something, `forget` answers that it failed, the adapter takes no turn of another conversation, and the next `forget` calls again under the same key.

### Changing the engine

14. **An engine changes only between two runs**, in both directions, for a change to or from `adam`. Any other change of engine is as today.
    - **The manager keeps the Bot file it runs until the connector says that the engine may change.** The word is a condition in the Bot's status, `bot.garam.sh/EngineReady`. It is between these two programs, and no name of interface 1.
    - **The word is for one change.** It carries the generation as `observedGeneration`, and the engine's name as its message and nothing else, since a status goes to garam in the cluster's report. The manager believes it only where both are those of the declaration as it stands. No condition means not yet.
    - **The connector takes it back** once a process on the new engine calls, or the declaration names another engine. It leaves the other conditions as they are.
    - **The `Running` condition says that the change waits**, and from which engine to which. Where the first workspace changes too it says that the two are changed one after the other. The connector logs why, as the turns that may be left and whether a way is in hand, each time that changes.
    - **The word is the bot's, and the record is a workspace's.** Of a bot with more than one workspace only the first of the declaration counts, the one its process works in.
    - **The engine that runs is that of the bot's process.** The manager writes it on the process's Pod, and the connector serves each call the engine of the Pod that calls. So a process never meets the other engine.
15. **The connector gives the word as it refuses to open a way.** From then on it opens none for that bot until the new process calls.
    - It refuses the first one after a run has ended, once no turn of before can come again: a process takes its next turn only when the one before it is answered or acknowledged.
    - **Every run of such a bot has a way.** Where bodies are on, the connector answers the workspace of a bot garam holds only with the tools of a way. Until it has them it answers `waiting_for_gateway`, to the `PUT` of a way too, for which the process waits today. That is so in four states: the declarations are not read, the bot's copy is late or of another uid, the tool proxy's trust is not read, and the connector's tools are not bound yet. A bot garam does not hold, or whose adapter does not answer `seesLeft`, opens no way, so it is given no word and is not moved.
    - **A way in hand is never refused.** The connector writes the way's name and run on the workspace before it answers, and deletes the name alone when the way ends. The run stays, since the same run may come again under another name. A `PUT` of the name or the run written there goes on with it, also after the connector started again. Two runs without a name are not the same run.
    - **A process that died may have left a turn.** The connector keeps on the workspace how many may be left, one more at each start of the bot's process, and counts a process as just started that it has no record of, or that it answered before without the tools of a way. It lets that many runs and one more begin and end first, each begun a minute or more after the last such start. A run without a name may be the one before, come again, and is none of them. So a bot none of whose runs has a name is given no word, whether or not its process started again, unless its engine was given no run since the change to it. garam hands out the oldest turn first and a left one once its 30 seconds are over, so each is among them.
    - An engine recorded as given no run since the change to it is left at once. That is kept on the workspace too, before the first way opens.
16. **A refused turn has not begun, and is not lost.** garam hands it to the new process, as the second of its three times. A turn that had been handed out before is one a process left, which is let through as above.
    - **A run opens its way before garam is told that it began** by `beginBotChatTurn`, which a cluster's bot does not call yet and needs for the work that starts by itself (garam ADR-0481). garam never hands out again what began, and shows it as cut off. Where the answer is `stop` or `gone`, or a 409, the process ends the way and starts no engine.
    - Work of that kind that has opened its way is ended on the engine it began on, as any run is.
17. **The body goes once the new process has called**: its Pod, volume, policies and identity are deleted. The workspace stays.
18. **Nothing gives up a run by itself.** An engine that cannot end its run holds the change. A person may stop the turn, or delete the body's Pod, after which its run may be done again on the other engine. An engine that is broken and asks for no turn opens no way, so it gets no word either. An administrator gets the bot out of both (decision 20).

### Where the code goes

19. **New packages, and few edits.**

    | Where | What |
    |---|---|
    | `bot/internal/bodyadapter`, `bot/cmd/body-adapter` | new: the adapter, on `internal/agentserver` |
    | `bot/pkg/bodyworkspace` | new: the provider, the Pod, the spec, the policies |
    | `bot/operator/internal/bodytoken` | new: the tokens of a body's boxes |
    | `bot/operator/internal/enginechange` | new: whether a bot's engine may change |
    | `bot/internal/runleft` | the program that ends what is left in the computer |
    | `bot/operator/internal/workspaceaccess` | `targetOf` picks the place by the engine that runs; `openWay` asks `enginechange` and keeps the way in hand; no workspace is answered without its tools where bodies are on; WAY-1 and TOK-1 answer a place's placeholders |
    | `bot/operator/internal/tokenbroker` | `IssueToken` hands a body's box to `bodytoken` |
    | `bot/operator/internal/controller` | the Bot file is kept while `EngineReady` is not said; the engine is written on the process's Pod |
    | `bot/operator/internal/declaration` | decision 20's annotation is dropped from what garam declares |
    | `bot/operator/cmd/connector`, the chart | the flags, the namespaces, the Roles, the admission policy, the `EgressPolicy` of each model route, and in `Served` the word that the declarations are not read |

    `bot/internal/bot` is not edited. Nothing is written on a Pod and no condition is set where bodies are off.

### When the engine is broken

20. **An administrator of the cluster may have one change done at once.** They write the annotation `bot.garam.sh/change-engine-now` on the Bot, with the generation of its declaration as the value. This alone ends an engine in the middle of a run.
    - **It is for the change of the declaration as it stands, and for that one alone.** Where the value is not the live generation nothing comes of it, so it ends with the next change of the declaration. The connector keeps the last generation it was used for on the workspace, and uses none twice. A declaration that changes before the engine has ended has the engine go on. After that the change goes on as any other: the word follows the declaration.
    - **The engine before ends first.** From the mark on, the connector serves no call of the bot's process. It waits for the calls in hand, closes the process's connections, ends every way of the bot, and then ends the body's Pod and stops the computer. Both keep their data.
    - **The word is given only once both Pods are known to be gone**: the API server holds neither, and agent-sandbox says that the computer's has ended. A Pod on a node that does not answer is not gone, and nothing here deletes one by force. The change waits, and the `Running` condition says for what, without a name of the cluster. So no two engines run at once under this mark either.
    - **Every way has ended before the word**, so the connector takes no write that comes late by the run before.
    - **What was not finished may be done twice.** garam hands a turn without an answer to the next engine, which begins it anew. That holds for what the turn had sent outside as well: a mail, or a write at a connector or another service, may go out a second time. Nothing takes the first one back.
    - **Neither the bot nor garam can write it.** The bot's ServiceAccount has no right, and the body's has its computer's alone. The connector, which may write Bots, drops the annotation from what garam declares, and its apply leaves an administrator's as it is.
    - **It does nothing for a bot with no record**, whose workspace was never made. Nothing runs there, and its StatefulSet may be deleted, in this case alone.
    - **It does nothing where the engine and the first workspace were changed together.** The workspace is put back first, and changed after the engine has changed. The StatefulSet is not deleted there: the workspace before still has its Pods, and nothing would see that they ended before the new engine starts.

## What is weaker than today

- **The value of the model's key is in the body, in the `brain` container.** Today it is in no Pod of a bot. A fault of the brain can leak it, and so can whoever may run a program in that container, which the connector may not (decision 6).
- **A faulty brain can use another key at the same address**, and a brain that runs keeps its key after it was changed or taken back. The gateway puts the key in today, and follows a change within seconds.
- **The list of models, and the refusal of tools and of files by address at the model's provider, are kept by the brain and not outside it**, so a faulty brain is not held to them.
- **garam does not see what a bot on Adam uses of its model.** The gateway counts it today at its LLM listener, and reads nothing of the brain's connection. The body's own record has it.
- **A bot on Adam talks with one person**, and does no work that a task, a bot or a time started (decision 13). Deleting the chat has the body forget it, which no real brain has been observed to do from this side, and moving the bot away deletes the volume. Whoever speaks first has the bot until their chat is deleted.
- **Neither engine knows the conversation of the other.** After a move the bot has its files and not what was said.
- **The body's token runs commands in the computer as any user, root too, and reads files as the node API does**, not as the user of the bot's commands. The computer holds no value of a secret.
- **Each change of engine costs a waiting turn one of its three times at garam.** Three in a row with no run between end it unanswered.
- **An administrator's change at once may do a turn twice**, with what it sent outside (decision 20).
- **`core`, `launcher` and `adapter` are kept from the network by the cluster's network policy alone.** Where the cluster does not enforce policies the place is not to be turned on. A plugin's container can make no IP socket whatever the policy.
- **Where bodies are on, a bot on another engine waits too while the tool proxy's trust cannot be read**: it does not start and gets no new tokens. Today one that declares no tool goes on without the place's.

Adam's own mark on what came from outside, its checkers and its approvals are not built. No bot has them today, so nothing is lost, and nothing is won by the move.

## How it is built

The first five are one pull request each. None of them needs a real model or turns anything on. All of them can start now.

| | What | What shows it |
|---|---|---|
| 1 | the adapter, and the program in the computer | interface 2's conformance suite against Adam's fake core; a task given twice, a core that ends in the middle, a process that leaves its group and clears its environment; a command that ends after its task, which starts no step; a second conversation and work of a task are refused, and the task stays open; a body whose conversation's name is lost takes no turn |
| 2 | the provider | interface 3's conformance suite on a fake API server; a test that holds the Pod to decision 8's table. A real API server takes the body's Pod and refuses each of these from the connector: another `command`, image or mount; `args`; an exec probe; `postStart`; a Secret by `env`, `envFrom`, a projected volume or `nodePublishSecretRef`, a second Secret, or one in another container; an init or ephemeral container; a shared process namespace; the node's user namespace; a token mounted; the body's folder in a plugin; a CSI volume of another driver or with another attribute; a socket that two containers mount, or one by `subPath`; another container's or body's policy; a Secret and a socket of two routes; a change of a route's policy; a patch of a Pod that is there; `exec` elsewhere or with no container named; a RoleBinding to a ClusterRole, another Role or another subject; a delete of a name that is not a body's; a token of `default`, for another audience or for longer. Its rights alone refuse attach, port-forward, network policies and Deployments, Jobs, StatefulSets and Sandboxes. The dry run finds the policy, also under a full quota, and does not take for it: no policy or binding, a binding that only audits, a policy of the same name with another text, a full quota, Pod Security, a missing right, a name that is taken; each time no body is made and the status says why |
| 3 | the tokens | the broker's tests: each box asks for each other box's token and is refused; no token without an open way; none for a Pod made again under the same name; the same answers after the connector started again; the next way waits for every container that took one, and where no word comes a gateway keeps none past a minute; a real sluice puts the value in, and no file of the Pod holds a token of the computer or of a tool |
| 4 | the change of engine | a fake garam that hands turns out again, with the bot's process, the connector and the manager each killed before and after each step, in both directions: each turn is done once and answered once, and none reaches garam's limit of three. The same with work that starts by itself, which garam never shows as cut off by a change; with two changes in a row, of which the first word changes nothing for the second; and with an answer garam did not take. The connector starts again in the middle of a run, which goes on. A process that starts in any of the four states without the tools of a way begins no run without one, and its `PUT` of a way waits too. A run that comes again under another name of its way goes on, and two runs without a name are not one. An engine that is broken, whose process asks for no turn or never ends the one it has: it stays until the mark, and with the mark, each part killed before and after each step, no two engines run at once, no way of the one before is open when the next begins, and a turn in hand is answered once and done twice at most; a mark of another generation does nothing. A way that takes 40 seconds to open: whether the process keeps the turn past garam's 30 seconds, and if not, that the turn ends within its three times |
| 5 | the flags and the chart, whose README says that installing it with bodies on needs the right to make the cluster-wide admission policy, that the key is put in after the connector found the policy, and how a key is changed | the chart renders the same bytes as before with the setting off, and the suites there pass unchanged. On an API server, the oldest the chart admits among them, with the rendered policy and the connector's account under the rendered Roles alone: no body is made where the policy or its binding is missing or the text differs, also once it was there. On a fake cluster: why a body waits is the Bot's status, and a declaration taken back opens the ways of the engine before |
| 6 | a k3s node on a disposable machine with KVM, with a fake model, and then a bot on a test cluster with a real one. **No cluster turns bodies on before the first of these passes** | on k3s: the mark ends the old computer's Pod before the new engine has a way; a body whose Pod waits says why, and the declaration taken back works on the old engine; a bot is moved, runs a command, answers, and is moved back; its known key is in no other container, environment, command line, log, event or file of the body's folder, also after the model refused it and after the brain crashed; a key of another name makes the body anew; the computer tries the body's address and is refused, and so is the brain at any address but the model's. On the test cluster: the conditions of garamsh/garam#4072 |

**The k3s half of the sixth passed** at commit `084070e9e` of this repository, in run 53231719331 of the workflow `bot k3s`: k3s v1.36.8+k3s1, MICA v0.5.0-dev.2 with its gateway, sluice v0.1.0-dev.18, and Adam v0.1.0-dev.6, with a fake model. Its other half, a bot on a test cluster with a real model, has not run. Neither has run with the container `answers`.

## Rejected alternatives

- **A second driver in the bot's process, on the Body contract.** Turns, answers, steps, redaction, stops and a restart in the middle of a task would each be written twice, in the package most others edit, and interface 7 would need a second dial.
- **The body inside the bot's Sandbox.** All its containers leave by one address, so the gateway could not tell the brain from a tool, and the commands would run beside the core.
- **A gateway of the bot's own beside the body.** The values of every token would be in the Pod, or in one more Pod for each bot.
- **The model's key as a placeholder too.** It guards against a reader that the split of brain and computer already keeps out, and the gateway would have to open the brain's connection. The owner decided so on 2026-12-26 (Adam ADR 0015), for a cluster's bots as well.
- **The connector copying the key from where the gateway has it.** It would need a right on Secrets, and would hold the value.
- **The connector writing the brain's `EgressPolicy`.** With the spec its own too, it could send the key to an address of its choice.
- **Tokens written into the Pod and renewed there.** A copy stays readable after its run, and each renewal races the end of one.
- **The connector's own token for the node API, passed on.** It opens every bot's Sandbox.
- **The bodies' identities in the Sandboxes' namespace.** The right to ask for tokens there would reach every other ServiceAccount of it, now or later.
- **A computer of its own for the body.** Each move would leave the bot's files behind.
- **A change at once, with the old engine finishing beside the new one.** Two engines would work on one set of files, and a turn handed out again would be done by both.
- **A change after a quiet time.** No length of it shows that the last turn was answered or acknowledged.
- **Asking garam whether the last run is over.** A run is over as well where its turn is handed out again.
- **Refusing a chat's way alone, and letting work that began run on.** The connector is not told which a run is, and interface 7 would have to say it. With the way opened first, no run has begun where one is refused.
- **A process that finishes on the old engine after it was given the new one.** It needs a word of interface 7 for "done", and an edit of the driver.

## Consequences

- A change of engine takes effect with the bot's next turn, which waits for the bot's process to start again and for its 30 seconds at garam to end. After a start of the bot's process it is the third turn, or a later one.
- A declaration that changes the engine and the first workspace at once does not take effect: the process before can no longer call for the workspace it worked in. So the two are changed one after the other (decision 20).
- Where nothing is kept of a bot, one turn is taken to be left (decision 15). A process that died several times before the first record, or a workspace that was deleted with its record, may leave more, and then a turn may be done by both engines. It is rare, and accepted.
- A manager that lost its lease may have read the word, stand still, and write the StatefulSet after the declaration was changed back and ways were opened again. The process is then replaced in the middle of a run. It must outlive its lease for that, which is accepted.
- What the bot's process reads from its Bot file, as its instructions, waits with a change of engine. What the connector serves from the declaration does not: where the bot may go, its tools, its services and its model route. A body its bot is leaving is the exception: it is not made anew for the new declaration's model while the process still runs on it. Until it is replaced, that body goes on with the model and the key it was made with, even where the declaration has dropped the account or `PaidKeys`: to take the key back at once, use decision 20 or end the key at the provider. Every other right is taken back at once, with one more exception: a bot made `confined` meanwhile has its ways out narrowed at once, while its session is confined with the change.
- A bot on Adam has two workloads to be placed, and costs the memory of both.
- The adapter follows two contracts, and a release of Adam's Body contract may need one of the adapter.
- Where bodies are on, the chart has two cluster-wide objects more, the admission policy and its binding, and whoever installs it needs the right to make them. They give none, and widen operator ADR 0091 decision 3.
- The admission policy knows the fields of a Pod by their names, and one that Kubernetes adds may pass it unseen, or have it refuse every body. So the policy is looked at again with each new version of Kubernetes.
- An administrator who lets bots run on Adam keeps a model's key and address in two places, and changes them in both.

## Signs the decision was wrong

- The adapter has to keep state of its own to make interface 2 true, or interface 2 grows members only Adam uses.
- A turn is done twice, or answered by neither engine, around a change.
- Bots wait for a change that never comes, and people delete Pods to get it, or mark bots to change at once as a matter of course.
- The model's key is found outside the `brain` container.
- The gateway cannot tell one container's socket from another's, so a policy for each container means nothing.
