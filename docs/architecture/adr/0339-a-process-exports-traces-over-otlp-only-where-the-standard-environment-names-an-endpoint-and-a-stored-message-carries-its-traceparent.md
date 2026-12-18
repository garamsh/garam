# ADR 0339: A process exports traces over OTLP only where the standard environment names an endpoint, and a stored message carries its traceparent

> Status: accepted
> Date: 2026-12-18

Drafted for #2961. garam-server's side is its `newObservability`, which
takes its exporter from `lib/tracing`.

## Context

- **garam made trace ids and kept them.** garam-server minted a trace id
  per request and wrote it on its log lines, but exported no span; the
  bot, its operator and the connectors made none.
- **A message is not one request.** A sender posts it, garam stores it,
  and the bot polls it later, on a request of its own. A `traceparent`
  header on the poll would make the bot the parent of garam's span, the
  wrong way round, and the poll is the bot's idle wait, not anyone's
  work.
- **Where telemetry goes is the deployment's.** garam brings up no
  collector and runs on PCs and clusters it does not operate (discussion
  10, §6: no new external infrastructure, addresses only as settings).

## Decision

1. **The standard environment is the only setting.** A process exports
   spans over OTLP where `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` or
   `OTEL_EXPORTER_OTLP_ENDPOINT` is set, and neither `OTEL_SDK_DISABLED`
   is `true` nor `OTEL_TRACES_EXPORTER` is `none`. Otherwise it exports
   nothing and opens no connection for it. The protocol is
   `http/protobuf` unless the `OTEL_EXPORTER_OTLP_*PROTOCOL` variables
   name `grpc`; the exporter reads the rest of its variables itself. No
   setting of garam's own names any of this.
2. **`lib/tracing` holds that rule, and `bot/pkg/tracing` is its twin.**
   Code under `bot/` imports nothing of garam outside it
   ([ADR-0218](./0218-garam-absorbs-garam-bot-under-bot-and-the-daemon-boundary-becomes-a-module-boundary.md)),
   so the bot keeps a copy, and a change to one is made to the other.
3. **A stored message carries the `traceparent` of the request that
   stored it.** garam writes it beside the message and answers it as the
   machine API's `Message.traceparent`, on every claim and hand-out. The
   bot starts its task's span as a child of it, so one trace runs from
   the request that posted the message to the task's end. The field is
   optional and telemetry: the hand-out's signature does not cover it,
   and a reader uses it for nothing but parenting its own spans.
4. **A long poll is not traced.** The bot's mailbox poll and a
   connector's declarations poll are each a process waiting, every 30 to
   50 seconds; tracing them would start a trace per wait. A bounded call
   a connector makes is traced with `otelhttp`.
5. **A span carries no message content, secret or token.** It names the
   route rather than the path (garam-server already rewrites
   `url.path`), and the bot's task span names the task's identifier and
   its outcome alone.

## Consequences

- A deployment that sets nothing sees no change: no exporter, no
  connection, the same log lines with the same trace ids.
- A deployment that points the variables at a collector sees a posted
  message's request and the bot's task under one trace.
- A declaration's change carries the trace of the request that wrote it
  as interface 4's `Change.traceparent` (release 0.14.0), so the
  connector's apply span and the operator's reconcile span, which reads
  it from the Bot's `garam.sh/traceparent` annotation, join that
  request's trace (#3102).
