/// Where a seat becomes a line of the Inbox (ADR-0475 decision 9).
/// garam writes no row for one yet, so the phone makes them here, and
/// nowhere else.
library;

import '../inbox/inbox_port.dart';
import '../inbox/inbox_sections.dart';
import '../l10n/app_localizations.dart';
import 'seats_port.dart';

/// [read] with what was known of the organizations it did not read.
SeatWaits keepUnread(SeatWaits? before, SeatWaits read) => SeatWaits([
  ...read.list,
  for (final wait in before?.list ?? const <SeatWait>[])
    if (wait.stand == SeatStand.application &&
        read.unread.containsKey(wait.org))
      wait,
], unread: read.unread);

/// [inbox] with a line for each of [waits]. A row of garam's that links
/// the same seat stands for it, so it is listed once. With [org], only
/// that organization's.
InboxList? withSeats(InboxList? inbox, List<SeatWait> waits, {String? org}) {
  final listed = {
    for (final row in inbox?.rows ?? const <InboxRow>[])
      if (!row.settled && !row.ended) row.thing,
  };
  final made = [
    for (final wait in waits)
      if ((org == null || wait.org == org) && !listed.contains(wait.seat))
        _row(wait),
  ];
  if (made.isEmpty) return inbox;
  return InboxList(
    rows: [...?inbox?.rows, ...made],
    yours: (inbox?.yours ?? 0) + made.length,
    counted: inbox?.counted ?? false,
    gaps: inbox?.gaps ?? const InboxList().gaps,
    more: inbox?.more ?? false,
    pages: inbox?.pages ?? 1,
    mailUnread: inbox?.mailUnread ?? false,
  );
}

InboxRow _row(SeatWait wait) {
  final from = wait.stand == SeatStand.application ? wait.member : wait.orgName;
  return InboxRow(
    id: 'seat:${wait.seat}',
    link: wait.seat,
    at: wait.at,
    what: InboxWhat.seat,
    from: from.isEmpty ? null : InboxSender(from, from),
    org: wait.org,
    orgName: wait.orgName,
    turn: true,
    read: true,
    seat: wait,
  );
}

String seatSubject(SeatWait wait, Words words) => switch (wait.stand) {
  SeatStand.application => words.seatAppliedSubject(wait.member, wait.name),
  SeatStand.request => words.seatRequestSubject(wait.orgName, wait.name),
  SeatStand.changed => words.seatChangedSubject(wait.orgName, wait.name),
};

/// The seat a line opens: its own, or the one garam's row links.
SeatWait? seatOf(InboxLine line, List<SeatWait> waits) =>
    line.head.seat ??
    waits.where((wait) => wait.seat == line.head.thing).firstOrNull;
