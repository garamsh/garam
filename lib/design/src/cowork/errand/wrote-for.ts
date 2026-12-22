import { particles } from "./josa";

// That a bot wrote something for an errand's assignee, as one line of
// text where no face of its own stands beside it.
export const wroteFor = (
  t: (word: "errand.wrote", vars: Record<string, string>) => string,
  bot: string,
  owner: string,
) =>
  t("errand.wrote", {
    bot,
    ga: particles(bot).ga,
    owner,
    eul: particles(owner).eul,
  });
