import { FileTextIcon, GitBranchIcon, PencilIcon } from "lucide-react";

import { ScreenAction } from "../components/screen-head";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { useEnv } from "./env";

const ITEM = "h-10 gap-2.5 rounded-row px-3";

// The one button a new skill starts from. An item the app cannot do is
// not drawn, and no button where it can do none.
export function NewMenu({
  write,
  file,
  github,
}: {
  write?: () => void;
  file?: () => void;
  github?: () => void;
}) {
  const { t } = useEnv();
  if (!write && !file && !github) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <ScreenAction className="font-[550]">{t("library.new")}</ScreenAction>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-62 rounded-2xl p-1.5">
        {write && (
          <DropdownMenuItem className={ITEM} onSelect={write}>
            <PencilIcon />
            {t("library.new.write")}
          </DropdownMenuItem>
        )}
        {file && (
          <DropdownMenuItem className={ITEM} onSelect={file}>
            <FileTextIcon />
            {t("library.new.file")}
          </DropdownMenuItem>
        )}
        {github && (
          <DropdownMenuItem className={ITEM} onSelect={github}>
            <GitBranchIcon />
            {t("library.new.github")}
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
