/// What holding a line of the Inbox offers.
library;

import '../tasks/tasks_port.dart';
import 'inbox_sections.dart';

enum LineAction { tomorrow, nextWeek, now, done, unread }

/// Nine in the morning of the next day, in the phone's time.
DateTime tomorrowMorning(DateTime now) =>
    DateTime(now.year, now.month, now.day + 1, 9);

/// Nine in the morning of the Monday that follows.
DateTime nextMonday(DateTime now) =>
    DateTime(now.year, now.month, now.day + 8 - now.weekday, 9);

/// [mine] are the tasks the person's turn lists by itself. A line with
/// something open is not put away, which garam refuses, and neither is
/// a task still the person's, which would stay in their turn.
List<LineAction> actionsOf(
  InboxLine line,
  List<TaskSummary> mine,
  DateTime now,
) {
  final off = line.rows.any((row) => row.later?.isAfter(now) ?? false);
  final own =
      line.task != null ||
      mine.any((task) => taskThing(task) == line.head.thing);
  // Put off and put away are marks garam keeps on its own rows.
  if (line.rows.any((row) => row.seat != null)) return const [];
  return [
    if (off) LineAction.now else ...[LineAction.tomorrow, LineAction.nextWeek],
    if (!own && !line.rows.any((row) => row.asks)) LineAction.done,
    if (line.rows.every((row) => row.read)) LineAction.unread,
  ];
}
