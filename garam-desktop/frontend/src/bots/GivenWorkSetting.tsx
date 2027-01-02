import {
  SettingsButton,
  SettingsFailure,
  SettingsGroup,
  SettingsRow,
  SettingsSwitch,
} from "@garam/design/settings/frame";
import { useCallback, useEffect, useState } from "react";

import { type Chosen, ChosenKind } from "../core/hub";
import type { Core } from "../core/place";
import { type Registration, RegistrationState } from "../core/registeredBots";
import { useT } from "../i18n";
import { message } from "../lib/message";
import type { Word } from "../messages.en";

type GivenWorkCore = Pick<
  Core,
  | "registrations"
  | "givenWork"
  | "setGivenWork"
  | "members"
  | "teams"
  | "teamBots"
>;

// Whose work starts a bot of the owner's at its organization, where
// the bot is in one: a personal bot has nobody's work but the owner's.
export function GivenWorkSetting({
  core,
  bot,
  called,
}: {
  core: GivenWorkCore;
  bot: string;
  called: string;
}) {
  const t = useT();
  const [registration, setRegistration] = useState<Registration>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    core.registrations().then(
      (all) =>
        setRegistration(
          all.find(
            (one) =>
              one.bot === bot && one.state === RegistrationState.StateActive,
          ),
        ),
      (error: unknown) =>
        setFailure(t("givenWork.readFailed", { reason: message(error) })),
    );
  }, [core, bot]);
  if (failure) return <SettingsFailure>{failure}</SettingsFailure>;
  if (!registration) return null;
  return (
    <WhoseWork
      core={core}
      bot={bot}
      called={called}
      registration={registration}
    />
  );
}

interface Setting {
  on: boolean;
  everybody: boolean;
  chosen: Chosen[];
}

// The most the core keeps of those chosen.
const MOST_CHOSEN = 40;

function WhoseWork({
  core,
  bot,
  called,
  registration,
}: {
  core: GivenWorkCore;
  bot: string;
  called: string;
  registration: Registration;
}) {
  const t = useT();
  const [kept, setKept] = useState<Setting>();
  const [isolated, setIsolated] = useState(true);
  // What is being chosen, until it is saved or dropped.
  const [draft, setDraft] = useState<Setting>();
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState<string>();

  const read = useCallback(async () => {
    const now = await core.givenWork(bot);
    setKept({
      on: now.on,
      everybody: now.everybody,
      chosen: now.chosen ?? [],
    });
    setIsolated(now.isolated);
  }, [core, bot]);
  useEffect(() => {
    read().catch((error: unknown) => {
      setFailure(t("givenWork.readFailed", { reason: message(error) }));
    });
  }, [read]);

  const save = async (next: Setting) => {
    setFailure(undefined);
    setSaving(true);
    try {
      await core.setGivenWork(bot, next);
      setKept(next);
      setDraft(undefined);
      await read();
    } catch (error) {
      setFailure(t("givenWork.saveFailed", { reason: message(error) }));
    } finally {
      setSaving(false);
    }
  };

  // Turning it on starts nothing until whose work is chosen and saved.
  const turn = (on: boolean) => {
    setFailure(undefined);
    if (!kept) return;
    if (on) setDraft({ ...kept, on: true });
    else if (kept.on) void save({ ...kept, on: false });
    else setDraft(undefined);
  };

  const shown = draft ?? kept;
  const label = t("givenWork.label", { name: called });
  return (
    <div className="flex flex-col gap-2">
      <SettingsGroup>
        <SettingsRow title={label} detail={t("givenWork.hint")} wrap>
          <SettingsSwitch
            label={label}
            checked={shown?.on ?? false}
            disabled={!kept || saving}
            onChange={turn}
          />
        </SettingsRow>
      </SettingsGroup>
      {shown?.on && (
        <>
          <p className="text-xs text-muted-foreground">
            {t("givenWork.told", { name: called })}
          </p>
          <Whose
            core={core}
            org={registration.organization}
            itself={registration.id}
            value={shown}
            disabled={saving}
            onChange={setDraft}
          />
        </>
      )}
      {draft && (
        <div className="flex flex-wrap items-center gap-2">
          <SettingsButton
            disabled={saving || (!draft.everybody && !draft.chosen.length)}
            onClick={() => void save(draft)}
          >
            {t("givenWork.save")}
          </SettingsButton>
          <SettingsButton
            variant="ghost"
            disabled={saving}
            onClick={() => setDraft(undefined)}
          >
            {t("givenWork.cancel")}
          </SettingsButton>
          {!draft.everybody && !draft.chosen.length && (
            <span className="text-xs text-muted-foreground">
              {t("givenWork.chooseOne")}
            </span>
          )}
        </div>
      )}
      {!isolated && (
        <p className="text-xs text-warning">
          {t("givenWork.notIsolated", { name: called })}
        </p>
      )}
      {failure && <SettingsFailure>{failure}</SettingsFailure>}
    </div>
  );
}

const GROUPS: [ChosenKind, Word][] = [
  [ChosenKind.KindPerson, "givenWork.people"],
  [ChosenKind.KindTeam, "givenWork.teams"],
  [ChosenKind.KindBot, "givenWork.bots"],
];

// Everybody who may write to the bot, or some by name.
function Whose({
  core,
  org,
  itself,
  value,
  disabled,
  onChange,
}: {
  core: GivenWorkCore;
  org: string;
  // The id the bot's own GRN ends with.
  itself: string;
  value: Setting;
  disabled: boolean;
  onChange: (value: Setting) => void;
}) {
  const t = useT();
  const [offered, setOffered] = useState<Chosen[]>([]);
  const [failure, setFailure] = useState<string>();
  const { everybody, chosen } = value;
  useEffect(() => {
    if (everybody) return;
    Promise.all([core.members(org), core.teams(org), core.teamBots(org)]).then(
      ([members, teams, bots]) => {
        setFailure(undefined);
        setOffered([
          // What the owner gives starts the bot whatever is chosen.
          ...(members ?? [])
            .filter((one) => !one.you)
            .map((one) => chosenOf(ChosenKind.KindPerson, one.id, one.name)),
          ...teams.map((one) =>
            chosenOf(ChosenKind.KindTeam, one.grn, one.name),
          ),
          ...bots
            .filter((one) => !one.id.endsWith(`/${itself}`))
            .map((one) => chosenOf(ChosenKind.KindBot, one.id, one.name)),
        ]);
      },
      (error: unknown) =>
        setFailure(t("givenWork.whoFailed", { reason: message(error) })),
    );
  }, [core, org, itself, everybody]);

  // One chosen earlier that the organization lists no more stays there
  // to be taken away.
  const all = [
    ...offered,
    ...chosen.filter((one) => !offered.some(({ id }) => id === one.id)),
  ];
  const radio = (word: Word, to: boolean) => (
    <label className="flex items-center gap-2 text-sm">
      <input
        type="radio"
        name="given-work"
        checked={everybody === to}
        disabled={disabled}
        onChange={() => onChange({ ...value, everybody: to })}
        className="size-4 accent-primary"
      />
      {t(word)}
    </label>
  );
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="sr-only">{t("givenWork.whose")}</legend>
      {radio("givenWork.everybody", true)}
      {radio("givenWork.byName", false)}
      {!everybody && (
        <div className="flex flex-col gap-3 pl-6">
          {GROUPS.map(([kind, word]) => {
            const ones = all.filter((one) => one.kind === kind);
            if (!ones.length) return null;
            return (
              <div
                key={kind}
                role="group"
                aria-label={t(word)}
                className="flex flex-col gap-1"
              >
                <span className="text-xs font-semibold">{t(word)}</span>
                {ones.map((one) => {
                  const ticked = chosen.some(({ id }) => id === one.id);
                  return (
                    <label
                      key={one.id}
                      className="flex items-center gap-2 text-sm"
                    >
                      <input
                        type="checkbox"
                        checked={ticked}
                        disabled={
                          disabled || (!ticked && chosen.length >= MOST_CHOSEN)
                        }
                        onChange={(event) =>
                          onChange({
                            ...value,
                            chosen: event.target.checked
                              ? [...chosen, one]
                              : chosen.filter(({ id }) => id !== one.id),
                          })
                        }
                        className="size-4 accent-primary"
                      />
                      {one.name}
                    </label>
                  );
                })}
              </div>
            );
          })}
          <p className="text-xs text-muted-foreground">
            {t("givenWork.botsAskers")}
          </p>
          {failure && <SettingsFailure>{failure}</SettingsFailure>}
        </div>
      )}
    </fieldset>
  );
}

const chosenOf = (kind: ChosenKind, id: string, name: string): Chosen => ({
  id,
  name: name || id,
  kind,
});
