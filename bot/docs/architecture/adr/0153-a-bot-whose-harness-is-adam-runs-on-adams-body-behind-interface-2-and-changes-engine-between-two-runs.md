# ADR 0153: A bot whose harness is `adam` runs on Adam's body behind interface 2, and changes engine between two runs

> Status: accepted
> Date: 2027-01-01

Decided for garamsh/garam#4072. Not built.

## Context

- Every engine so far is a program inside one workspace, and the bot's process speaks interface 2 with an adapter there. Adam (garamsh/adam, read at `2daa98298f10966b1960ac3e0c5716a2d32e1666`) is a body: a Pod with a container for its core, one for its launcher and one for each plugin, which works on a computer outside it and is spoken to by its Body contract.
- One bot at a time is to move to it by a setting and back by the same one. What it has in hand ends where it began, and nothing is lost or done twice.
- An engine's name is open (garam ADR-0445), and a place refuses a name it has no image for (ADR 0140).
- An adapter knows a task it was given before by its name. Another engine does not, so a turn that comes again after a change would be done twice.
- garam hands a turn out until it is answered, or until the poll after it acknowledges one that got no answer (garamsh/garam-server at `0884613b0273e659347076f413677fe57ccd1a62`, ADR 0486). It hands one out three times at most, 30 seconds apart at least where another process had it, the oldest first, and each time under a new `run`.

## Decision

### Where it is set

1. **The setting is the bot's `agent.harness`, `adam`.** The declaration, garam's API and this project's interfaces keep their shape.
2. **A place runs it only where its administrator gave the connector the images of the body**, off by default. It needs garam, the tool proxy, and the agent-sandbox place with its node API. Without them the name is refused `unsupported`, as any unknown harness is today, and nothing else differs.

### The three parts

3. **The bot's process keeps its one driver. An adapter in the body's Pod speaks interface 2 to it and the Body contract to the core**, as the ACP bridge does for its engines (ADR 0048).
   - A task is one `Say`, whose key is the task's name, so a task given again is the same input. The task ends with the text that answers that input. A stop is a `Cancel`.
   - The adapter asks the core for its status every 5 seconds and reports a body that hangs as failed, so the connector makes the Pod again and keeps the body's volume.
   - It refuses a session that asks for what Adam has not: a confined bot (ADR 0115), the configuration files of another harness, a model for each task.
   - It is held to interface 2's release 0.22.0, which garamsh/garam#4069 brings. It names a task's cause of failure, `credentialRefused`, `balanceEmpty` or `usageLimit`, where the body's report says which, and never from the words. The brain's report of a stop is a `notice`.
4. **The bot's workspace is Adam's computer.** It stays the same Sandbox, with its files, its services and its plugins, and its `EgressPolicy` without the route to the model.
   - `--agent-image` names for `adam` the image of the engine bots move from. A Sandbox with no data volume loses its files where its image changes (ADR 0103), so a move changes none, and the files are there after it in either direction.
   - The adapter that is the first process of that image is given no token, so it serves nobody.
5. **A new provider of interface 3 makes the body's Pod beside that Sandbox.** It hands every call about the workspace to the agent-sandbox provider, and takes the dial and the token files to the adapter.
   - It writes the spec from the declaration and the place's configuration. The adapter adds the bot's instructions and model, and configures the core.
   - The Pods are in a namespace of their own, at the Pod Security level `restricted`, under a policy that lets no traffic in or out.
6. **The body's token for its computer is of an identity of the body's own**, a ServiceAccount in the bodies' namespace. A Role in the Sandboxes' namespace gives it the node API's `exec` and file calls on that one Sandbox. The connector asks for its tokens, each of 10 minutes and for the node API's audience.
   - **The connector can ask for a token of no other ServiceAccount than the bodies'.** Kubernetes lets a right to `create` tokens be narrowed by name, since the name is in the request's path. The names here are made at runtime, so the namespace is the bound: the right is held in the bodies' namespace alone, where there are only these and `default`, which has no rights. No identity is made in the Sandboxes' namespace.
   - **Making a Role cannot be narrowed by name**, since a `create` carries the name in its body. Kubernetes refuses a Role with a right its maker lacks, so the connector can pass on only what it holds in that namespace.
   - **An admission policy of the chart holds the connector to the form of what it makes** (`ValidatingAdmissionPolicy`, which is no webhook), and is there only where bodies are on. A Role names one Sandbox and these calls. A RoleBinding names a ServiceAccount of the bodies' namespace. A body's Pod runs the administrator's images by digest, and mounts a Secret in `brain` alone. The connector may run a program in the container `adapter` and in no other.

### Secrets

7. **The one secret whose value is in the body's Pod is the model's key, in the `brain` container alone.** Interface 2's own token, which opens the adapter and nothing else, is in the adapter's as at any workspace. Every other container that reaches something holds a placeholder. The node's egress gateway puts the value in, as it does for a workspace today (ADR 0108).
   - **The brain holds the key** as Adam's ADR 0015 decides it, on its condition that nothing the model can ask for reads the brain's process or files. The condition holds here: the model's commands and files are on the computer, which is another Pod in another namespace, and no brain has a tool of its own that runs commands or reads files.
   - **The administrator puts the key into the bodies' namespace** as a Secret, and gives the connector its name for each `ModelProvider` that bodies may use. The connector names the Secret in the Pod, as a file of the `brain` container. It has no right on a Secret, and neither reads nor copies the value. The namespace holds no other Secret.
   - **Who can read that Secret:** the cluster's administrator, whoever they let read it or make Pods there, and the node a body runs on. The connector and the manager have no right to read it, and the admission policy keeps the connector from mounting it elsewhere and from a program in `brain`. A body has the Secret of its own bot's model route and sees no other: its Pod has no token for the API server and no way to it. Bots on one route have one key, as at the gateway today.
   - **The brain's door opens the model's address and nothing else.** The brain's TLS ends at the model's API, so the gateway sees no key there.
   - **The brain keeps to the models of the bot's `ModelProvider`**, which the connector writes into the spec. It refuses another before a request, and turns on no tool that runs at the model's provider. The gateway keeps both today.
   - **Money has no limit at the gateway today** (garamsh/sluice at `dca580c5ad3c0253c92b81d16e30417d037c5f19`, ADR 0021). A body has one for each task, which the brain keeps, where the administrator gives it with the prices. A limit for each key is the model provider's, as today.
   - **Each container that has a door has a gateway socket of its own**, mounted in it alone, with an `EgressPolicy` of its own that names its destinations. MICA decided this door for a body in a cluster and has not built it (garamsh/mica at `57b8077230565b326a1dcbc49b71b8242932b628`, ADR 0219, "A body in a cluster uses the node's sluice").
   - **A token that changes is asked for and never handed over in advance.** The gateway asks the connector's token broker, which answers a box only for what the connector's own record gives that box. So a token is renewed because it is asked for again.
8. **What each part sees and can do:**

   | Part | Sees | Can do |
   |---|---|---|
   | `core` | the body's folder: the spec, the conversation, the journal | tell each plugin what to do; no network |
   | `launcher` | the body's folder, each plugin's start socket | start and end plugins; no network |
   | `adapter` (new) | the body's folder; what the bot's process says to it; the placeholder of the computer's token; the token interface 2 is opened with, which opens nothing else | every call of the Body contract; reach the node API, for this one Sandbox, to end its processes |
   | `brain` | the instructions, the conversation, the model's key | reach the one address of the bot's model |
   | `computer` connection | the commands and their output, the placeholder of the computer's token | reach the node API, for this one Sandbox |
   | `tools` connection, one for each server | that server's calls and answers, its placeholder | reach that server at the tool proxy |
   | the computer (the workspace) | the bot's files, the placeholders of its services | what the bot's `EgressPolicy` opens, as today |
   | the bot's process | turns, answers, steps; its own token for garam, as today | speak interface 2 through the connector; it has no address of the body |
   | the connector | the tokens it issues; the name of the model key's Secret and never its value | make and delete the Pod, the Sandbox, the policies and the identity |
   | the node's gateway | the values of tokens; of the brain, the address it calls | put a value in for the box and the destination it is bound to |

   - `core`, `launcher` and `adapter` share a user and the body's folder, and are our programs. No plugin mounts that folder.
   - The adapter may change the spec. That gives it no destination and no key: both are bound to the containers by the connector.
   - The model's key is in no other container, and in no environment variable, command line, log, error, event, record or saved state.
   - **What the model has run cannot reach the key.** The command runs in the computer, a virtual machine and a Pod of another namespace. The bodies' namespace lets no traffic in, the gateway opens the computer no address of a body, and nothing in a body mounts a folder of the computer. What comes back is the answer of a call, read by the `computer` container, which has no key and no way into `brain`.

### What must hold as it does today

9. **Asking a person** stays garam's tool, served by the connector. The bot asks through the `tools` connection of `hub`, by the way of its run.
10. **What came from outside** is still marked by garam, by the run (garam ADR-0450, ADR-0481), and the core changes nothing of it. A turn is a person's input, with a quoted message behind its marks (ADR 0148). What a tool, a command or a file says is of an untrusted source to Adam.
11. **A run's tokens** (ADR 0149). The bot's process opens and ends a way for each run as before.
    - At a body, WAY-1 and TOK-1 answer placeholders in place of tokens, so what is written into the Pod opens nothing.
    - The broker issues a tool's token only while the bot has an open way, for that way and its run, and the gateway keeps it no longer than ADR 0149 decision 17 says.
12. **A run's processes** (ADR 0149). When a task has ended the session reads `ending`. The adapter halts the body where an action is open, has a program of ours in the computer end every process there but the computer's first, and lets the body go on. It reads `idle` once that program says that none is left.
    - Where it cannot say so for five minutes, the connector stops the computer and starts it again, which ends them all and keeps the files as any stop does.
13. **One body talks in one conversation**, since Adam has one for each brain and no call to forget it. The adapter takes the conversation of its first turn. It gives the core no turn of another conversation and no work that a task, a bot or a time started, so nobody is told what another person said (ADR 0110).
    - It ends such a task `failed` with a line that says why. The task at garam stays open: only the bot's tool finishes one, and no tool was called.
    - **Before the first bot that is no trial is moved, deleting a chat has to delete the conversation from the body's volume.** Either Adam gets a call for it or the connector makes the body anew. Until then `forget` answers that it failed.

### Changing the engine

14. **An engine changes only between two runs**, in both directions, for a change to or from `adam`. Any other change of engine is as today.
    - **The manager keeps the Bot file it runs until the connector says that the engine may change.** The word is a condition in the Bot's status, `bot.garam.sh/EngineReady`. It is between these two programs, and no name of interface 1.
    - **The word is for one change.** It carries the generation as `observedGeneration`, and the engine's name as its message and nothing else, since a status goes to garam in the cluster's report. The manager believes it only where both are those of the declaration as it stands. No condition means not yet.
    - **The connector takes it back** once a process on the new engine calls, or the declaration names another engine. It leaves the other conditions as they are.
    - **The engine that runs is that of the bot's process.** The manager writes it on the process's Pod, and the connector serves each call the engine of the Pod that calls. So a process never meets the other engine.
15. **The connector gives the word as it refuses to open a way.** From then on it opens none for that bot until the new process calls.
    - It refuses the first one after a run has ended, once no turn of before can come again: a process takes its next turn only when the one before it is answered or acknowledged.
    - **A process that died may have left a turn.** The connector keeps on the workspace how many may be left, one more at each start of the bot's process, so a start of its own loses nothing. It lets that many runs and one more begin and end first, each begun a minute or more after the last such start. garam hands out the oldest turn first and a left one once its 30 seconds are over, so each is among them.
    - An engine that was given no run since the change to it is left at once. That is kept on the workspace too, before the first way opens.
16. **A refused turn has not begun, and is not lost.** garam hands it to the new process, as the second of its three times. A turn that had been handed out before is one a process left, which is let through as above.
    - **A run opens its way before garam is told that it began.** That holds for the work that starts by itself (garam ADR-0481) as well as for a chat. garam never hands out again what began, and shows it as cut off. Today a cluster's bot takes chats alone, and calls no `beginBotChatTurn`; the change that brings the call puts it after the way.
    - Work of that kind that has opened its way is ended on the engine it began on, as any run is.
17. **The body goes once the new process has called**: its Pod, volume, policies and identity are deleted. The workspace stays.
18. **Nothing gives up a run by itself.** An engine that cannot end its run holds the change. A person may stop the turn, or delete the body's Pod, after which its run may be done again on the other engine.

### Where the code goes

19. **New packages, and few edits.**

    | Where | What |
    |---|---|
    | `bot/internal/bodyadapter`, `bot/cmd/body-adapter` | new: the adapter, on `internal/agentserver` |
    | `bot/pkg/bodyworkspace` | new: the provider, the Pod, the spec, the policies |
    | `bot/operator/internal/bodytoken` | new: the tokens of a body's boxes |
    | `bot/operator/internal/enginechange` | new: whether a bot's engine may change |
    | `bot/internal/runleft` | the program that ends what is left in the computer |
    | `bot/operator/internal/workspaceaccess` | `targetOf` picks the place by the engine that runs; `openWay` asks `enginechange`; WAY-1 and TOK-1 answer a place's placeholders |
    | `bot/operator/internal/tokenbroker` | `IssueToken` hands a body's box to `bodytoken` |
    | `bot/operator/internal/controller` | the Bot file is kept while `EngineReady` is not said; the engine is written on the process's Pod |
    | `bot/operator/cmd/connector`, the chart | the flags, the namespaces, the Roles, the admission policy |

    `bot/internal/bot` is not edited. Nothing is written on a Pod and no condition is set where bodies are off.

## What is weaker than today

- **The value of the model's key is in the body, in the `brain` container.** Today it is in no Pod of a bot. A fault of the brain can leak it, and so can whoever may run a program in that container, which the connector may not (decision 6).
- **The list of models is kept by the brain and not outside it**, so a faulty brain is not held to it.
- **garam does not see what a bot on Adam uses of its model.** The gateway counts it today at its LLM listener, and reads nothing of the brain's connection. The body's own record has it.
- **A bot on Adam talks with one person**, and does no work that a task, a bot or a time started (decision 13). Until what that decision asks for is built, deleting the chat leaves the conversation on the body's volume, and moving the bot away deletes it.
- **Neither engine knows the conversation of the other.** After a move the bot has its files and not what was said.
- **The computer's file calls read as the node API does**, not as the user of the bot's commands. The computer holds no value of a secret, so what this adds is the bot's own files.
- **`core`, `launcher` and `adapter` are kept from the network by the cluster's network policy alone.** Where the cluster does not enforce policies the place is not to be turned on. A plugin's container can make no IP socket whatever the policy.

Adam's own mark on what came from outside, its checkers and its approvals are not built. No bot has them today, so nothing is lost, and nothing is won by the move.

## How it is built

The first five are one pull request each. None of them needs a real model or turns anything on. The first two can start at once. The other three start after garamsh/garam#4067, which changes the token broker, the connector's program and how the gateway drops a run's tokens.

| | What | What shows it |
|---|---|---|
| 1 | the adapter, and the program in the computer | interface 2's conformance suite against Adam's fake core; a task given twice, a core that ends in the middle, a process that leaves its group and clears its environment; a second conversation and work of a task are refused, and the task stays open |
| 2 | the provider | interface 3's conformance suite on a fake API server; a test that holds the Pod to the table of decision 8, so it fails for a Secret in any container but `brain`, or as an environment variable or an argument, for a second Secret, for a socket of another container, and for the body's folder in a plugin's; the brain's policy names the model's address alone; each form the admission policy refuses is refused by a real API server |
| 3 | the tokens | the broker's tests: each box asks for each other box's token and is refused; no token without an open way; a real sluice puts the value in, and no file of the Pod holds a token of the computer or of a tool |
| 4 | the change of engine | a fake garam that hands turns out again, with the bot's process, the connector and the manager each killed before and after each step, in both directions: each turn is done once and answered once, and none reaches garam's limit of three. The same with work that starts by itself, which garam never shows as cut off by a change; with two changes one after the other, of which the first word changes nothing for the second; and with an answer garam did not take |
| 5 | the flags and the chart | the chart renders the same bytes as before with the setting off, and the suites there pass unchanged; in the kind suite one bot with a fake model is moved, runs a command, answers, and is moved back. Its known key is then looked for in every other container, the environments, the command lines, the logs, the events and the body's folder, also after the model refused it and after the brain crashed; the computer tries the body's address and is refused, and so is the brain at any address but the model's |
| 6 | a bot on a test cluster with a real model | the conditions of garamsh/garam#4072 |

The sixth waits for the socket for one container of a Pod, which MICA has to build.

## Rejected alternatives

- **A second driver in the bot's process, on the Body contract.** Turns, answers, steps, redaction, stops and a restart in the middle of a task would each be written twice, in the package most others edit, and interface 7 would need a second dial.
- **The body inside the bot's Sandbox.** All its containers leave by one address, so the gateway could not tell the brain from a tool, and the commands would run beside the core.
- **A gateway of the bot's own beside the body.** The values of every token would be in the Pod, or in one more Pod for each bot.
- **The model's key as a placeholder too.** It guards against a reader that the split of brain and computer already keeps out, and the gateway would have to open the brain's connection. The owner decided so on 2026-12-26 (Adam ADR 0015), for a cluster's bots as well.
- **The connector copying the key from where the gateway has it.** It would need a right on Secrets, and would hold the value.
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
- All of the declaration's other changes wait with a change of engine.
- A bot on Adam has two workloads to be placed, and costs the memory of both.
- The adapter follows two contracts, and a release of Adam's Body contract may need one of the adapter.
- The chart has an object for the whole cluster more, the admission policy and its binding, where bodies are on. It gives no right (operator ADR 0091).
- An administrator who lets bots run on Adam keeps a model's key in two places, and changes it in both.

## Signs the decision was wrong

- The adapter has to keep state of its own to make interface 2 true, or interface 2 grows members only Adam uses.
- A turn is done twice, or answered by neither engine, around a change.
- Bots wait for a change that never comes, and people delete Pods to get it.
- The model's key is found outside the `brain` container.
- The gateway cannot tell one container's socket from another's, so a policy for each container means nothing.
