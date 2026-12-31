# ADR 0153: A bot whose harness is `adam` runs on Adam's body behind interface 2, and changes engine between two runs

> Status: accepted
> Date: 2027-01-01

Decided for garamsh/garam#4072. Not built.

## Context

- Every engine so far is a program inside one workspace, and the bot's process speaks interface 2 with an adapter there. Adam (garamsh/adam, read at `2daa98298f10966b1960ac3e0c5716a2d32e1666`) is a body: a Pod with a container for its core, one for its launcher and one for each plugin, which works on a computer outside it and is spoken to by its Body contract.
- One bot at a time is to move to it by a setting and back by the same one. What it has in hand ends where it began, and nothing is lost or done twice.
- An engine's name is open (garam ADR-0445), and a place refuses a name it has no image for (ADR 0140).
- garam hands out a chat turn again, with the same `run`, until a later poll acknowledges it. An adapter knows a task it was given before by its name. Another engine does not.

## Decision

### Where it is set

1. **The setting is the bot's `agent.harness`, `adam`.** The declaration, garam's API and this project's interfaces keep their shape.
2. **A place runs it only where its administrator gave the connector the images of the body**, off by default. It needs garam, the tool proxy, and the agent-sandbox place with its node API. Without them the name is refused `unsupported`, as any unknown harness is today, and nothing else differs.

### The three parts

3. **The bot's process keeps its one driver. An adapter in the body's Pod speaks interface 2 to it and the Body contract to the core**, as the ACP bridge does for its engines (ADR 0048).
   - A task is one `Say`, whose key is the task's name, so a task given again is the same input. The task ends with the text that answers that input. A stop is a `Cancel`.
   - The adapter asks the core for its status every 5 seconds and reports a body that hangs as failed, so the connector makes the Pod again and keeps the body's volume.
   - It refuses a session that asks for what Adam has not: a confined bot (ADR 0115), the configuration files of another harness, a model for each task.
4. **The bot's workspace is Adam's computer.** It stays the same Sandbox, with its files, its services and its plugins, and its `EgressPolicy` without the route to the model.
   - `--agent-image` names for `adam` the image of the engine bots move from. A Sandbox with no data volume loses its files where its image changes (ADR 0103), so a move changes none, and the files are there after it in either direction.
   - The adapter that is the first process of that image is given no token, so it serves nobody.
5. **A new provider of interface 3 makes the body's Pod beside that Sandbox.** It hands every call about the workspace to the agent-sandbox provider, and takes the dial and the token files to the adapter.
   - It writes the spec from the declaration and the place's configuration. The adapter adds the bot's instructions and model, and configures the core.
   - The Pods are in a namespace of their own, at the Pod Security level `restricted`, under a policy that lets no traffic in or out.
6. **The body's token for its computer is of an identity of the body's own.** The connector makes a ServiceAccount for each body, whose Role names that one Sandbox and the node API's `exec` and file calls alone, and asks for its tokens. It gains the rights for this in the Sandboxes' namespace only.

### Secrets

7. **The one secret whose value is in the body's Pod is the model's key, in the `brain` container alone.** Interface 2's own token, which opens the adapter and nothing else, is in the adapter's as at any workspace. Every other container that reaches something holds a placeholder. The node's egress gateway puts the value in, as it does for a workspace today (ADR 0108).
   - **The brain holds the key** as Adam's ADR 0015 decides it, on its condition that nothing the model can ask for reads the brain's process or files. The condition holds here: the model's commands and files are on the computer, which is another Pod in another namespace, and no brain has a tool of its own that runs commands or reads files.
   - **The administrator puts the key into the bodies' namespace** as a Secret, and gives the connector its name for each `ModelProvider` that bodies may use. The connector names the Secret in the Pod, as a file of the `brain` container. It has no right on a Secret, and neither reads nor copies the value. The namespace holds no other Secret, since who may make a Pod there may mount any of them.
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
   - The computer cannot reach the brain's container: the policy of the bodies' namespace lets nothing in, and the gateway opens the computer no address of a body.

### What must hold as it does today

9. **Asking a person** stays garam's tool, served by the connector. The bot asks through the `tools` connection of `hub`, by the way of its run.
10. **What came from outside** is still marked by garam, by the run (garam ADR-0450, ADR-0481), and the core changes nothing of it. A turn is a person's input, with a quoted message behind its marks (ADR 0148). What a tool, a command or a file says is of an untrusted source to Adam.
11. **A run's tokens** (ADR 0149). The bot's process opens and ends a way for each run as before.
    - At a body, WAY-1 and TOK-1 answer placeholders in place of tokens, so what is written into the Pod opens nothing.
    - The broker issues a tool's token only while the bot has an open way, for that way and its run, and tells the gateway to keep it ten seconds.
12. **A run's processes** (ADR 0149). When a task has ended the session reads `ending`. The adapter halts the body where an action is open, has a program of ours in the computer end every process there but the computer's first, and lets the body go on. It reads `idle` once that program says that none is left.
    - Where it cannot say so for five minutes, the connector stops the computer and starts it again, which ends them all and keeps the files as any stop does.
13. **One body talks in one conversation.** Adam has one conversation for each brain and no call to forget it. The adapter takes the conversation of its first turn, and answers a turn of any other, and a task of none, with a line that says why, without giving it to the core. So nobody is told what another person said (ADR 0110).

### Changing the engine

14. **An engine changes only between two runs.** It holds in both directions, for a change to or from `adam`. Any other change of engine is as today.
    - The manager keeps the Bot file it runs until the connector says that the engine may change, in a condition of the Bot's status, `EngineReady`. It is between these two programs, and interface 1 gains nothing.
    - The connector says so as it refuses to open a way. It refuses the first one of another `run` than the last, once it has seen the last run's way end in the same life of the bot's process. garam hands out a later turn to a process only after the earlier one is acknowledged, so the earlier one comes to no engine again.
    - The refused turn began nowhere. garam hands it out again to the process on the new engine.
    - An opening of the last run again is let through, and so is the first one after the connector or the bot's process has started, since a run may be in hand then.
    - An engine that was given no run since the change to it is left at once. The connector writes on the workspace that it was given one before it opens the first way.
15. **The body goes with the change away from it**: its Pod, volume, policies and identity are deleted once the condition is set. The workspace stays.
16. **Nothing gives up a run by itself.** An engine that cannot end its run holds the change, and the condition says so. A person may stop the turn, or delete the body's Pod, after which its run may be done again on the other engine.

### Where the code goes

17. **New packages, and few edits.**

    | Where | What |
    |---|---|
    | `bot/internal/bodyadapter`, `bot/cmd/body-adapter` | new: the adapter, on `internal/agentserver` |
    | `bot/pkg/bodyworkspace` | new: the provider, the Pod, the spec, the policies |
    | `bot/operator/internal/bodytoken` | new: the tokens of a body's boxes |
    | `bot/operator/internal/enginechange` | new: whether a bot's engine may change |
    | `bot/internal/runleft` | the program that ends what is left in the computer |
    | `bot/operator/internal/workspaceaccess` | `targetOf` picks the place by the engine that runs; `openWay` asks `enginechange`; WAY-1 and TOK-1 answer a place's placeholders |
    | `bot/operator/internal/tokenbroker` | `IssueToken` hands a body's box to `bodytoken` |
    | `bot/operator/internal/controller` | the Bot file is kept while `EngineReady` is not said |
    | `bot/operator/cmd/connector`, the chart | the flags, the namespace, the Role |

    `bot/internal/bot` is not edited.

## What is weaker than today

- **The value of the model's key is in the body, in the `brain` container.** Today it is in no Pod of a bot. A fault of the brain can leak it, and so can whoever may run a command in the bodies' Pods, which the connector's right to write the adapter's files allows. The connector uses it for the adapter's container alone.
- **The list of models is kept by the brain and not outside it**, so a faulty brain is not held to it.
- **garam does not see what a bot on Adam uses of its model.** The gateway counts it today at its LLM listener, and reads nothing of the brain's connection. The body's own record has it.
- **A bot on Adam talks with one person**, and does no work given by a task or a bot (decision 13). Deleting the chat does not delete the conversation from the body's volume; moving the bot away does.
- **Neither engine knows the conversation of the other.** After a move the bot has its files and not what was said.
- **The computer's file calls read as the node API does**, not as the user of the bot's commands. The computer holds no value of a secret, so what this adds is the bot's own files.
- **`core`, `launcher` and `adapter` are kept from the network by the cluster's network policy alone.** Where the cluster does not enforce policies the place is not to be turned on. A plugin's container can make no IP socket whatever the policy.

Adam's own mark on what came from outside, its checkers and its approvals are not built. No bot has them today, so nothing is lost, and nothing is won by the move.

## How it is built

The first five are one pull request each. None of them needs a real model or turns anything on.

| | What | What shows it |
|---|---|---|
| 1 | the adapter, and the program in the computer | interface 2's conformance suite against Adam's fake core; a task given twice, a core that ends in the middle, a process that leaves its group and clears its environment |
| 2 | the provider | interface 3's conformance suite on a fake API server; a test that holds the Pod to the table of decision 8, so it fails for a Secret in any container but `brain`, or as an environment variable or an argument, for a second Secret, for a socket of another container, and for the body's folder in a plugin's; the brain's policy names the model's address alone |
| 3 | the tokens | the broker's tests: each box asks for each other box's token and is refused; no token without an open way; a real sluice puts the value in, and no file of the Pod holds a token of the computer or of a tool |
| 4 | the change of engine | a fake garam that hands turns out again, with the bot's process, the connector and the manager each killed before and after each step, in both directions: each turn is done once and answered once |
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
- **A computer of its own for the body.** Each move would leave the bot's files behind.
- **A change at once, with the old engine finishing beside the new one.** Two engines would work on one set of files, and a turn handed out again would be done by both.
- **A change after a quiet time.** No length of it shows that the last turn was acknowledged.
- **A process that finishes on the old engine after it was given the new one.** It needs a word of interface 7 for "done", and an edit of the driver.

## Consequences

- A change of engine takes effect with the bot's next turn, which waits for the bot's process to start again and for its lease at garam to end, and spends one of its three hand-outs. After a start of the connector or the process it is the turn after that.
- All of the declaration's other changes wait with a change of engine.
- A bot on Adam has two workloads to be placed, and costs the memory of both.
- The adapter follows two contracts, and a release of Adam's Body contract may need one of the adapter.
- An administrator who lets bots run on Adam keeps a model's key in two places, and changes it in both.

## Signs the decision was wrong

- The adapter has to keep state of its own to make interface 2 true, or interface 2 grows members only Adam uses.
- A turn is done twice, or answered by neither engine, around a change.
- Bots wait for a change that never comes, and people delete Pods to get it.
- The model's key is found outside the `brain` container.
- The gateway cannot tell one container's socket from another's, so a policy for each container means nothing.
