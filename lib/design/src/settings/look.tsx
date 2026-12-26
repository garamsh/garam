import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../ui/select";
import { useEnv } from "./env";
import {
  SettingsFailure,
  SettingsGroup,
  SettingsPage,
  SettingsRow,
} from "./frame";

export type Theme = "system" | "light" | "dark";
export type Language = "system" | "en" | "ko";

// The languages are named in their own, so a person who cannot read the
// current one can still find theirs.
const OWN_NAME = { en: "English", ko: "한국어" };

export function LookSettings({
  theme,
  chooseTheme,
  language,
  chooseLanguage,
  failure,
}: {
  theme: Theme;
  chooseTheme: (theme: Theme) => void;
  language: Language;
  chooseLanguage: (language: Language) => void;
  failure?: string;
}) {
  const { t } = useEnv();
  const row = <Value extends string>(
    id: string,
    label: string,
    value: Value,
    choices: readonly (readonly [Value, string])[],
    choose: (value: Value) => void,
  ) => (
    <SettingsRow id={id} title={label}>
      <Select value={value} onValueChange={(next) => choose(next as Value)}>
        <SelectTrigger aria-label={label} className="min-w-36">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {choices.map(([one, name]) => (
            <SelectItem key={one} value={one}>
              {name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </SettingsRow>
  );
  return (
    <SettingsPage title={t("prefs.look")}>
      <div className="flex flex-col gap-3">
        <SettingsGroup>
          {row<Theme>(
            "theme",
            t("prefs.theme"),
            theme,
            [
              ["system", t("prefs.themeSystem")],
              ["light", t("prefs.themeLight")],
              ["dark", t("prefs.themeDark")],
            ],
            chooseTheme,
          )}
          {row<Language>(
            "language",
            t("prefs.language"),
            language,
            [
              ["system", t("prefs.languageSystem")],
              ["en", OWN_NAME.en],
              ["ko", OWN_NAME.ko],
            ],
            chooseLanguage,
          )}
        </SettingsGroup>
        {failure && <SettingsFailure>{failure}</SettingsFailure>}
      </div>
    </SettingsPage>
  );
}
