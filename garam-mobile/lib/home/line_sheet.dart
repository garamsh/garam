/// The sheet a held line of the Inbox opens.
library;

import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../inbox/inbox_sections.dart';
import '../inbox/line_actions.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_sheet_rows.dart';
import 'inbox_line_row.dart';

String actionLabel(LineAction action, Words words) => switch (action) {
  LineAction.tomorrow => words.laterTomorrow,
  LineAction.nextWeek => words.laterNextWeek,
  LineAction.now => words.laterNow,
  LineAction.done => words.inboxDone,
  LineAction.unread => words.inboxUnreadMark,
};

LineIcon _icon(LineAction action) => switch (action) {
  LineAction.tomorrow => LineIcon.sunrise,
  LineAction.nextWeek => LineIcon.calendar,
  LineAction.now => LineIcon.undo,
  LineAction.done => LineIcon.check,
  LineAction.unread => LineIcon.mail,
};

/// [line] as it stands at the head, and what can be done with it.
Future<LineAction?> chooseLineAction(
  BuildContext context,
  InboxLine line,
  List<LineAction> actions, {
  required DateTime Function() now,
}) => chooseRow<LineAction>(context, [
  for (final action in actions)
    (
      value: action,
      leading: Line(
        _icon(action),
        size: TaskScreenMeasures.sheetIcon,
        color: paletteOf(context).mutedForeground,
      ),
      label: actionLabel(action, Words.of(context)),
    ),
], head: InboxLineRow(line, now: now, onOpen: null));
