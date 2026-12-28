// Package hostworkspace implements the workspace provider interface (api/workspace/v1alpha1) on the
// host the provider runs on, inside an OS sandbox: the PC daemon's default (ADR 0220). Its workspaces
// run the host's own tools, so it reports Capabilities.HostTools and a spec names no image (HOST-1).
//
// One workspace is one bubblewrap process tree. An outer bubblewrap makes a user namespace and a
// network namespace with nothing but loopback, and the guest helper's net stage (package guest) brings
// loopback up there. An inner bubblewrap then makes the workspace's own user, mount, PID, IPC and UTS
// namespaces with every capability dropped and an environment built from nothing: the host's system
// paths read-only, its own folder at v1alpha1.DataPath, a private /tmp and /run, and no other host
// path, so no home folder, agent socket or display is there, but the spec's socket directories, each
// bound read-only at its path (SOCK-1). The guest helper's serve stage confines itself with Landlock
// to write under those folders alone and to connect to no Unix socket outside its domain but its
// egress proxy's and those of the socket directories, starts the entrypoint and serves Exec,
// ReadFile, WriteFile and Dial on a Unix socket the provider made.
//
// Each run of a workspace is held by a process of its own on the host, its runner (RunnerMain, garam
// ADR-0395): the sandbox, which dies with it, the egress proxy, the log and the lock of the login folder. The
// provider lays the run out, hands it over the runner's control socket and holds the runner's lease; nothing
// of the workspace's environment is on a command line. A runner is the provider's child and ends with it, or,
// with Config.StartRunner, outlives it, and a provider made anew takes it over.
// A browser has a runner of its own where BrowserRunners starts it, which holds the browser's pipe as well.
//
// The workspace sends out only through an HTTP proxy of its runner, reached at
// guest.ProxyPort on the workspace's loopback and named by its HTTP_PROXY and HTTPS_PROXY; a run on the
// PC's own network, that of a Bot whose isolation is off, is named it too, at a port the kernel picks and
// with a word made for the run, and may go around it. The proxy
// resolves each destination and allows an address that the spec's Egress rules allow, or, with no
// rule and Config.PublicNetwork on, a public address alone, as package publicaddr decides it
// (NET-1). UDP leaves no workspace.
//
// With Config.EgressGateway set, a workspace whose spec names its Bot reaches the PC's egress
// gateway, sluice run on its own by the desktop app (bot ADR 0096): a destination on the list the
// desktop wrote for the Bot goes, by CONNECT, through the Bot's proxy socket, which puts in a secret
// bound for it or tunnels it, and an absolute http URL of the host "egress" goes to the Bot's LLM
// socket. Every other destination is held to the rules above. Such a workspace has its proxy whatever
// else it reaches, and its tools trust the host's roots and the CA the gateway makes for its Bot,
// which the desktop writes beside the Bot's sockets: SSL_CERT_FILE and the like name a file of both in
// the proxy's folder, written again when the CA changes. The proxy on the host names the Bot's sockets
// by their paths at each connection, so it reaches the gateway's new ones once the gateway starts
// again with new keys. No sandbox binds the gateway's folder, so a workspace connects by path to no
// Bot's proxy or LLM socket, its own included, nor to the gateway's control socket or the desktop's
// token broker beside them: the provider refuses a gateway folder in a folder every workspace sees,
// and a read-only path or socket directory that holds it or lies in it.
//
// A workspace runs its engine on the person's own login for it (bot ADR 0099): the engine's login
// folder, as its Profile names it, is bound read-write at the same path below the workspace's HOME,
// with the configuration in it read-only and a missing entry a read-only empty one, so that the
// engine renews its login there and cannot write or make what a later run would read. The Bot's
// repository's configuration is read-only too, and the proxy tunnels the engine's own sign-in and
// model hosts unopened. The provider reads no file of a login.
//
// Every sandbox refuses io_uring (io_uring_setup, io_uring_enter and io_uring_register), which opens sockets
// with no socket call, and the kernel's key calls (add_key, request_key and keyctl) by a seccomp filter the
// helper's net stage gives bubblewrap. It shows none of the kernel's lists of keys, and has an empty session
// keyring of its own.
//
// Each workspace's spec and desired state are recorded under Config.StateDir, so a restart of the
// provider starts again every workspace that was running, and a stop keeps its folder. No snapshot
// is taken (SNAP-3).
//
// Config.Limits holds a workspace's runner and what runs under it to ceilings on memory and CPU (garam
// ADR-0469), where StartRunner makes the runner a unit of its own that is delegated. The runner keeps the
// sandbox, its helper and the entrypoint in a control group of their own, has what the entrypoint and
// Exec start join the conversation's (garam ADR-0472) and, for an engine that takes a shell prefix,
// moves each command into a group of its own, asked over a socket of its folder that the sandbox sees. A
// workspace's Resources, or those of them Config.Chosen answers, lower those ceilings. Without Limits
// the sandbox bounds no memory or CPU. It bounds no disk in either case.
//
// Config.Unsandboxed is developer mode: the workspace sees the host's files as they are, with no
// Landlock, no capability dropped and no key call refused, and its proxy lets it reach any destination. It keeps a network
// namespace of its own, so that two workspaces' ports do not meet, and its own folder, /tmp and /run.
// It enforces no egress rule, so it takes none, and it is not a conforming implementation of
// interface 3: it exists for development alone.
//
// A Sandbox checks that the host builds a workspace's sandbox: it runs true outside any workspace,
// in a sandbox built by the code that builds a workspace's, with the guest helper's run stage in
// the serve stage's place, and sends nothing out. The daemon checks with one at its start, so that
// a host that cannot make a workspace is reported then.
//
// A Sandbox also starts a Bot's browser (StartBrowser, bot ADR 0106 decision 4), a sandbox of a
// second kind built by the same code: the pinned chrome-headless-shell, its own sandbox on, in a
// sandbox that writes its profile folder, /workspace/downloads and /tmp alone, with the helper's
// run stage making the files it creates without the execute bit. Its DevTools pipe is the two
// descriptors the stage passes it, which the Browser's Read and Write are the ends of. Its egress
// socket is its own and its proxy takes a list of names alone: a name on the list, on port 80 or
// 443, at a public address that is not the PC's own. It holds no secret, no sign-in host and no
// trusted root, and a name that resolves to a loopback, private, link-local or node address, like
// an address given as the host, is refused.
package hostworkspace
