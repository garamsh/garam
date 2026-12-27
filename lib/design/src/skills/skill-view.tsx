import {
  BookOpenIcon,
  ChevronRightIcon,
  EyeIcon,
  GitBranchIcon,
  PackageIcon,
  ScaleIcon,
  UsersIcon,
} from "lucide-react";
import { Fragment, type ReactNode, useState } from "react";

import { cn } from "../lib/class-names";
import { SettingsList, SettingsRow, SettingsTile } from "../settings/frame";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "../ui/breadcrumb";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "../ui/dialog";
import { Bare } from "./bare";
import { useEnv } from "./env";
import type { License, Origin } from "./library-port";

// The only addresses drawn as links.
const GITHUB = "https://github.com/";

function LicenseDialog({
  license,
  close,
}: {
  license: License;
  close: () => void;
}) {
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto p-6 sm:max-w-2xl">
        <DialogTitle className="text-lg font-[650]">{license.spdx}</DialogTitle>
        <DialogDescription className="sr-only">
          {license.spdx}
        </DialogDescription>
        <p className="text-xs whitespace-pre-wrap wrap-anywhere">
          {license.text}
        </p>
      </DialogContent>
    </Dialog>
  );
}

function Line({
  icon,
  title,
  detail,
  press,
  href,
  children,
}: {
  icon: ReactNode;
  title: string;
  detail?: string;
  press?: () => void;
  href?: string;
  children?: ReactNode;
}) {
  const { open } = useEnv();
  const all =
    "text-left wrap-anywhere outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring focus-visible:after:ring-inset";
  return (
    <li>
      <SettingsRow
        leading={<SettingsTile>{icon}</SettingsTile>}
        title={
          href ? (
            <a
              href={href}
              target="_blank"
              rel="noreferrer"
              className={all}
              onClick={(event) => {
                if (!open) return;
                event.preventDefault();
                open(href);
              }}
            >
              {title}
            </a>
          ) : press ? (
            <button type="button" onClick={press} className={all}>
              {title}
            </button>
          ) : (
            title
          )
        }
        detail={detail}
        wrap
      >
        {children}
        {(href || press) && (
          <ChevronRightIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
        )}
      </SettingsRow>
    </li>
  );
}

// Where a text is from, as a row.
function Source({ origin }: { origin: Origin }) {
  const { t } = useEnv();
  const { kind, author, repository, path, commit, version, org } = origin;
  if (kind === "own") return null;
  const linked = repository?.startsWith(GITHUB);
  const title =
    kind === "file" ? t("library.pickedFile") : (org ?? author ?? "");
  return (
    <Line
      icon={kind === "org" ? <UsersIcon /> : <GitBranchIcon />}
      title={title || t("library.from.github")}
      detail={repository?.replace("https://", "")}
      href={
        linked
          ? commit
            ? `${repository}/tree/${commit}/${path ?? ""}`
            : repository
          : undefined
      }
    >
      {(version !== undefined || commit) && (
        <span className="text-sm text-muted-foreground">
          {version !== undefined ? `v${version}` : commit?.slice(0, 7)}
        </span>
      )}
    </Line>
  );
}

// One skill: where it is from, and the text a bot reads as bare text.
export function SkillView({
  crumbs,
  name,
  summary,
  body,
  origin,
  left = 0,
  unchecked,
  commitNamed,
  used,
  action,
  notice,
  children,
  foot,
  className,
}: {
  // The screens above this one, each with the way back to it.
  crumbs: { label: string; go: () => void }[];
  name: string;
  summary: string;
  body: string;
  origin: Origin;
  // Programs and other files left out.
  left?: number;
  // garam checked none of it, and says so.
  unchecked?: boolean;
  // The address the text is from named the commit itself.
  commitNamed?: boolean;
  // Where a skill of the person's own is used, and how to change that.
  used?: { words: string; change?: () => void };
  action?: ReactNode;
  notice?: ReactNode;
  // What stands between the rows and the text.
  children?: ReactNode;
  // What stands under the text.
  foot?: ReactNode;
  className?: string;
}) {
  const { t } = useEnv();
  const [licensed, setLicensed] = useState(false);
  const { license } = origin;
  const rows = unchecked || left > 0 || used || origin.kind !== "own";
  return (
    <div
      className={cn(
        "mx-auto w-full max-w-220 pt-3 pb-16 max-md:pt-4",
        className,
      )}
    >
      <Breadcrumb>
        <BreadcrumbList>
          {crumbs.map((crumb) => (
            <Fragment key={crumb.label}>
              <BreadcrumbItem>
                <button
                  type="button"
                  onClick={crumb.go}
                  className="hover:text-foreground"
                >
                  {crumb.label}
                </button>
              </BreadcrumbItem>
              <BreadcrumbSeparator />
            </Fragment>
          ))}
          <BreadcrumbItem>
            <BreadcrumbPage className="text-muted-foreground wrap-anywhere">
              {name}
            </BreadcrumbPage>
          </BreadcrumbItem>
        </BreadcrumbList>
      </Breadcrumb>
      <div className="mt-3 flex min-h-11 flex-wrap items-center gap-3">
        <h1 className="screen-title min-w-0 flex-1 basis-60 wrap-anywhere">
          {name}
        </h1>
        {action}
      </div>
      {summary && (
        <p className="mt-3 text-name leading-6 wrap-anywhere text-muted-foreground">
          {summary}
        </p>
      )}
      {commitNamed && (
        <p className="mt-4 text-sm text-warn">{t("library.commitNamed")}</p>
      )}
      {notice}
      {rows && (
        <div className="mt-7">
          <SettingsList label={name}>
            {unchecked && (
              <Line
                icon={<EyeIcon />}
                title={t("library.unchecked")}
                detail={t("library.unchecked.read")}
              />
            )}
            {left > 0 && (
              <Line
                icon={<PackageIcon />}
                title={t("library.left", { count: String(left) })}
                detail={t("library.left.about")}
              />
            )}
            {used && (
              <Line
                icon={<BookOpenIcon />}
                title={t("library.used")}
                detail={used.words}
                press={used.change}
              >
                {used.change && (
                  <span aria-hidden className="text-sm text-muted-foreground">
                    {t("library.used.change")}
                  </span>
                )}
              </Line>
            )}
            <Source origin={origin} />
            {license && (
              <Line
                icon={<ScaleIcon />}
                title={t("library.license")}
                detail={license.spdx}
                press={() => setLicensed(true)}
              />
            )}
          </SettingsList>
        </div>
      )}
      {children}
      {/* An organization's skill that was not read has no text. */}
      {(body || origin.kind !== "org") && (
        <div className="mt-8">
          <Bare read label={t("library.body")} after={body} />
        </div>
      )}
      {foot}
      {licensed && license && (
        <LicenseDialog license={license} close={() => setLicensed(false)} />
      )}
    </div>
  );
}
