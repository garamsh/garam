# ADR 0147: A workspace on a PC reaches no network of that PC, at a public address either, amending ADR 0055

> Status: accepted
> Date: 2026-12-28

## Context

- Whether a Bot reaches the owner's home network is for the owner to open, and that opening is decided after the release. Until then it is closed on every system.
- Refusing private ranges closes a home network at IPv4. With IPv6, and at a school or an office, the devices beside a PC have public addresses, which differ from the internet's only by the network the PC's interface is in.
- [Garam ADR-0477](../../../../docs/architecture/adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md) decision 24 has the networks of the PC refused in garam's Linux on macOS and Windows. The egress gateway refuses the networks of its host's interfaces to what a Bot names at a public address ([sluice ADR 0019](https://github.com/garamsh/sluice/blob/dev/docs/architecture/adr/0019-the-gateway-refuses-every-address-that-is-not-public-and-a-workspaces-named-destination-or-a-model-api-alone-may-be-at-an-internal-one.md)).

## Decision

1. **The PC's addresses are refused with the networks of its interfaces,** wherever ADR 0055 refuses the host's own: by the host sandbox's proxy, by the daemon where it resolves a declared host, and by the container provider's filter. An address that carries one for NAT64 is refused as the one it carries.
2. **An interface whose prefix is shorter than 8 bits in IPv4 or 16 in IPv6 has no network here,** and its address alone is refused. A VPN that takes all traffic may have `/0` or `/1`, which would close the internet. The gateway has the same bounds.
3. **The addresses are read at each connection, before and after it is made, and at each resolution,** so Wi-Fi, a VPN or a container bridge that comes or goes counts at once. Where they cannot be read, nothing is reached and no declared host resolves.
4. **An open connection of the sandbox's proxy ends within a second once its address is in a network of the PC's.** Any other stays, and all stay while the addresses cannot be read.
5. **A rule that names a private address is held to what it names.** The daemon writes none; another caller of interface 3 may. Developer mode has no sandbox and is held to nothing here on a PC that runs its bots itself.
6. **The container provider's filter has the networks of the workspace's last start,** as it has the addresses (ADR 0055).

Interface 3 does not change: its NET-1 says what a workspace must not reach at least.

## Rejected

- **Refusing the networks at the PC's gateway alone.** The sandbox's proxy connects by itself to what the gateway does not serve.
- **The routing table in place of the interfaces' prefixes.** It has routes to far networks and, under a VPN, to the whole internet, so it does not tell which devices are beside the PC.
- **Every prefix as it is.** One interface of a VPN could close the internet for every Bot.

## Consequences

- On a network of public addresses, such as a university's, the public services of the PC's own network are closed to its Bots, a sign-in or model host among them.
- A device of the home network behind another router, with a public address of another network, is not told from the internet.

## Signs the decision was wrong

- Bots on a public network cannot do their work because a service they need is beside the PC.
- A VPN gives an interface a prefix of 8 bits or longer that takes in services Bots need.
