# lib/tracing

The trace setup of a garam process (#2961). `Start` sets the process's
tracer provider and the W3C trace-context propagator; `NewExporter`
answers the OTLP span exporter alone, for a process that builds its
own provider. Both read the standard `OTEL_*` variables and nothing
else: where neither `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` nor
`OTEL_EXPORTER_OTLP_ENDPOINT` is set, or `OTEL_SDK_DISABLED` is `true`,
or `OTEL_TRACES_EXPORTER` is `none`, no span is exported and no
connection is opened for one.

- **Imported by** `connector/` and garam-server's `platform/`, by
  version. Code under `bot/` keeps its own copy,
  `bot/pkg/tracing`, since it imports nothing of garam outside `bot/`
  (ADR-0218).
- **Gate:** `make -C lib/tracing ci`.
