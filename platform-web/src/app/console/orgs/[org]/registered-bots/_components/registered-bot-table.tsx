"use client";

import Link from "next/link";

import { DataTable, type ColumnDef } from "@/components/data-table";
import { StatusDot, type StatusTone } from "@/components/status-dot";
import type { RegisteredBot } from "@/features/orgs";
import type { Copy } from "@/app/console/orgs/[org]/registered-bots/_components/copy";
import type { Locale } from "@/lib/locale";
import { slugFromGrn } from "@/lib/grn";
import { Button } from "@garam/design/ui/button";

import { isolationLabel, LocalTime, placeLabel } from "./bot-place";

const TONE: Record<RegisteredBot["state"], StatusTone> = {
  requested: "warn",
  invited: "info",
  active: "ok",
  ended: "neutral",
};

/**
 * Registered bots as a table: each bot's place and isolation beside its
 * state, a place change since acceptance, and the way into its review.
 * Nothing in a row refuses a bot for where it runs.
 */
export function RegisteredBotTable({
  org,
  bots,
  copy,
  locale,
  label,
  empty,
}: {
  org: string;
  bots: RegisteredBot[];
  copy: Copy;
  locale: Locale;
  label: string;
  empty: string;
}) {
  const columns: ColumnDef<RegisteredBot, unknown>[] = [
    { accessorKey: "name", header: copy.colName },
    {
      id: "owner",
      header: copy.colOwner,
      accessorFn: (bot) => bot.owner.name,
    },
    {
      id: "state",
      header: copy.colState,
      accessorFn: (bot) => bot.state,
      cell: ({ row }) => (
        <StatusDot
          tone={TONE[row.original.state]}
          label={copy[`state.${row.original.state}`]}
        />
      ),
    },
    {
      id: "place",
      header: copy.colPlace,
      accessorFn: (bot) => placeLabel(copy, bot),
      cell: ({ row }) => (
        <div className="flex flex-col">
          <span>{placeLabel(copy, row.original)}</span>
          {row.original.runsOn !== undefined && (
            <span className="text-xs text-muted-foreground">
              {copy[`notice.${row.original.runsOn}`]}
            </span>
          )}
        </div>
      ),
    },
    {
      id: "isolation",
      header: copy.colIsolation,
      accessorFn: (bot) => isolationLabel(copy, bot),
    },
    {
      id: "changed",
      header: copy.colChanged,
      accessorFn: (bot) => bot.placeChangedAt ?? "",
      cell: ({ row }) =>
        row.original.placeChangedAt === undefined ? null : (
          <LocalTime value={row.original.placeChangedAt} locale={locale} />
        ),
    },
    {
      id: "review",
      header: () => <span className="sr-only">{copy.review}</span>,
      enableSorting: false,
      cell: ({ row }) => (
        <div className="flex justify-end">
          <Button asChild variant="ghost" size="sm">
            <Link
              href={`/console/orgs/${encodeURIComponent(org)}/registered-bots/${encodeURIComponent(slugFromGrn(row.original.grn))}`}
            >
              {copy.review}
            </Link>
          </Button>
        </div>
      ),
    },
  ];

  return (
    <DataTable
      label={label}
      columns={columns}
      data={bots}
      getRowId={(bot) => bot.grn}
      empty={<p className="text-muted-foreground">{empty}</p>}
    />
  );
}
