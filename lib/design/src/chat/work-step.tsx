import { duration, lasted, stepText, useNow, type WorkStep } from "./work";
import { WorkMark } from "./work-mark";
import type { Say } from "./words";

// What an output lost from its middle stands as.
function output(step: WorkStep, say: Say) {
  const text = step.output ?? "";
  const cut = step.outputCut;
  if (!cut || cut.at === undefined || !text) return text;
  // The sizes are the place's, in bytes, and `at` with them.
  const bytes = new TextEncoder().encode(text);
  const read = new TextDecoder();
  return [
    read.decode(bytes.slice(0, cut.at)),
    say("work.omitted", { bytes: cut.bytes - bytes.length }),
    read.decode(bytes.slice(cut.at)),
  ].join("\n");
}

/**
 * One step in the panel: what it acts on, how long it took, and its
 * command and output. Its title is the panel's head.
 */
export function WorkStepView({ step, say }: { step: WorkStep; say: Say }) {
  const now = useNow(step.state === "running");
  const { target } = stepText(step, say);
  const said = output(step, say);
  // A command stands whole in the box below.
  const described = step.command ? undefined : target;
  const missing = !said
    ? step.outputCut
      ? say("work.outputGone")
      : step.state === "running"
        ? say("work.outputAtEnd")
        : undefined
    : undefined;
  return (
    <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
      {(described || !!step.exitCode) && (
        <div className="flex items-center gap-2.5 px-1 pb-3 text-sm">
          <WorkMark state={step.state} say={say} />
          <span className="min-w-0 flex-1 truncate">{described}</span>
          {!!step.exitCode && (
            <span className="shrink-0 text-destructive">
              {say("work.exit", { code: step.exitCode })}
            </span>
          )}
          <span className="shrink-0 text-muted-foreground tabular-nums">
            {duration(lasted(step, now), say)}
          </span>
        </div>
      )}
      {(step.command || said) && (
        <pre
          tabIndex={0}
          role="region"
          aria-label={say("work.output")}
          className="overflow-x-auto rounded-card border bg-card px-3.5 py-3 font-mono text-xs leading-relaxed text-muted-foreground outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
        >
          {step.command && (
            <span className="block text-foreground">{step.command}</span>
          )}
          {step.command && said && "\n"}
          {said}
        </pre>
      )}
      {missing && (
        <p className="px-1 pt-3 text-sm text-muted-foreground">{missing}</p>
      )}
    </div>
  );
}
