import { Button } from "@garam/design/ui/button";
import { Input } from "@garam/design/ui/input";
import { Textarea } from "@garam/design/ui/textarea";
import { useState } from "react";

import type { HubCore, NewBot, Participant } from "./hub";
import { message } from "./message";

// What the form asks nothing about. A bot of this PC reaches its model
// with the user's own login, so the model's host is what it may reach.
const DEFAULTS: Omit<NewBot, "name" | "soul"> = {
  role: "",
  harness: "claude-code",
  internet: ["api.anthropic.com"],
  size: "",
  sessionFiles: false,
};

export function NewBotForm({
  core,
  created,
  cancel,
}: {
  core: HubCore;
  created: (bot: Participant) => void;
  cancel: () => void;
}) {
  const [name, setName] = useState("");
  const [soul, setSoul] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string>();
  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setFailure(undefined);
    core.createBot({ ...DEFAULTS, name, soul }).then(created, (error) => {
      setFailure(`Couldn’t create the bot: ${message(error)}`);
      setBusy(false);
    });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">New bot</h1>
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        Name
        <Input
          autoFocus
          value={name}
          onChange={(event) => setName(event.target.value)}
          className="font-normal"
        />
      </label>
      <label className="flex flex-col gap-1.5 text-sm font-medium">
        SOUL
        <Textarea
          value={soul}
          onChange={(event) => setSoul(event.target.value)}
          placeholder="Who it is and how it works"
          className="min-h-32 font-normal"
        />
      </label>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <Button
          type="button"
          variant="outline"
          onClick={cancel}
          disabled={busy}
        >
          Cancel
        </Button>
        <Button type="submit" disabled={busy || !name.trim()}>
          {busy ? "Creating…" : "Create bot"}
        </Button>
      </div>
    </form>
  );
}
