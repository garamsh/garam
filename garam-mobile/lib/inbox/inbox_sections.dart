/// The two parts of the Inbox (ADR-0496): what is the person's turn,
/// and what else came.
library;

import '../comments/comments_port.dart';
import '../tasks/tasks_port.dart';
import 'inbox_port.dart';

/// The rows of one thing, drawn as one line. [rows] run from the
/// oldest.
class InboxLine {
  const InboxLine(this.key, this.rows, {this.task});

  final String key;
  final List<InboxRow> rows;

  /// The person's own task the line is of.
  final TaskSummary? task;

  /// The open question, else the newest row.
  InboxRow get head =>
      rows.reversed.where((row) => row.asks).firstOrNull ?? rows.last;

  DateTime get at => rows.last.at;
}

class Sections {
  const Sections({
    this.yours = const [],
    this.tasks = const [],
    this.news = const [],
  });

  final List<InboxLine> yours;

  /// The person's own tasks that no line stands for.
  final List<TaskSummary> tasks;
  final List<InboxLine> news;
}

String taskThing(TaskSummary task) => 'grn:${task.org}/iam/task/${task.id}';

bool _putOff(InboxRow row, DateTime now) => row.later?.isAfter(now) ?? false;

/// The rows of a thing make one line, but two open questions never do,
/// since each takes its own answer.
List<InboxLine> linesOf(Iterable<InboxRow> rows) {
  final newest = [...rows]..sort((a, b) => b.at.compareTo(a.at));
  final lines = <String, List<InboxRow>>{};
  final asked = <String>{};
  for (final row in newest) {
    final second = row.asks && !asked.add(row.thing);
    final key = second ? '${row.thing}#${row.id}' : row.thing;
    (lines[key] ??= []).insert(0, row);
  }
  return [for (final e in lines.entries) InboxLine(e.key, e.value)];
}

/// [mine] are the tasks the person's turn lists by itself. One with a
/// row is listed once, by the row, and one put off is not waiting.
Sections sectionsOf(List<InboxRow> rows, List<TaskSummary> mine, DateTime now) {
  final off = {
    for (final row in rows)
      if (!row.settled && _putOff(row, now)) row.thing,
  };
  final own = {
    for (final task in mine)
      if (!off.contains(taskThing(task))) taskThing(task): task,
  };
  final yours = <InboxLine>[];
  final news = <InboxLine>[];
  final listed = <String>{};
  for (final line in linesOf(rows.where((row) => !row.settled))) {
    final thing = line.head.thing;
    listed.add(thing);
    final task = own[thing];
    if (task != null ||
        line.rows.any((row) => row.turn && !_putOff(row, now))) {
      yours.add(InboxLine(line.key, line.rows, task: task));
    } else {
      news.add(line);
    }
  }
  return Sections(
    yours: yours,
    tasks: [
      for (final e in own.entries)
        if (!listed.contains(e.key)) e.value,
    ],
    news: news,
  );
}

/// The number of the person's turn, said wherever it is: what the PCs
/// hold and garam's count of its lines, with the seat lines
/// the phone adds to it. Where garam's list was not read, [mine] are
/// listed by themselves and counted here.
int turnCount(int onPcs, InboxList? inbox, List<TaskSummary> mine) =>
    onPcs + (inbox?.yours ?? 0) + ((inbox?.counted ?? false) ? 0 : mine.length);

final _task = RegExp(r'^grn:([^/]+)/iam/task/([^/]+)$');
final _bot = RegExp(r'^grn:([^/]+)/iam/bot/[^/]+$');
final _message = RegExp(
  r'^grn:([^/]+)/iam/direct-message/(user|bot|seat)/([^/]+)$',
);
final _page = RegExp(r'^grn:([^/]+)/iam/document/([^/]+)$');

/// The task whose question a line opens, where it has one to show.
TaskKey? questionOf(InboxLine line) {
  final head = line.head;
  final at = _task.firstMatch(head.thing);
  if (at == null || head.what == InboxWhat.unknown) return null;
  final shows =
      head.question != null ||
      head.what == InboxWhat.ask ||
      head.what == InboxWhat.answer ||
      (line.task?.asks ?? false);
  return shows ? (org: at[1]!, id: at[2]!) : null;
}

/// The task a line opens whole.
TaskKey? taskOf(InboxLine line) {
  final head = line.head;
  final at = _task.firstMatch(head.thing);
  if (at == null || head.what == InboxWhat.unknown) return null;
  return head.title.isEmpty ? null : (org: at[1]!, id: at[2]!);
}

/// The bot's card a line opens, and the bot whose chat holds it.
({String org, String orgName, String bot, String card})? cardOf(
  InboxLine line,
) {
  final head = line.head;
  final card = head.card;
  final at = _bot.firstMatch(head.thing);
  if (card == null || at == null) return null;
  return (
    org: at[1]!,
    orgName: head.orgName ?? at[1]!,
    bot: head.thing,
    card: card,
  );
}

/// The organization's page a line opens, where it can be read. The copy
/// of a personal page is in no organization and does not open here.
({String org, String orgName, String id})? pageOf(InboxLine line) {
  final head = line.head;
  final at = _page.firstMatch(head.thing);
  if (at == null || at[1] == 'root') return null;
  if (head.what == InboxWhat.unknown || head.title.isEmpty) return null;
  return (org: at[1]!, orgName: head.orgName ?? at[1]!, id: at[2]!);
}

/// The conversation a line opens, and the address of the other in it.
({String org, String orgName, String other})? messageOf(InboxLine line) {
  final head = line.head;
  final at = _message.firstMatch(head.thing);
  if (at == null) return null;
  final (org, kind, id) = (at[1]!, at[2]!, at[3]!);
  return (
    org: org,
    orgName: head.orgName ?? org,
    // A person's address is in no organization.
    other: kind == 'user' ? 'grn:root/iam/user/$id' : 'grn:$org/iam/$kind/$id',
  );
}

/// The comment a line opens, where its newest words are one. The copy of
/// a personal page is in no organization and does not open here.
CommentPlace? commentOf(InboxLine line) {
  final head = line.head;
  const words = {InboxWhat.comment, InboxWhat.mention, InboxWhat.reply};
  if (!words.contains(head.what) || head.title.isEmpty) return null;
  final hash = head.link.indexOf('#comment=');
  if (hash < 0) return null;
  final comment = head.link.substring(hash + '#comment='.length);
  final task = _task.firstMatch(head.thing);
  final at = task ?? _page.firstMatch(head.thing);
  if (comment.isEmpty || at == null || at[1] == 'root') return null;
  return CommentPlace(
    org: at[1]!,
    orgName: head.orgName ?? at[1]!,
    id: at[2]!,
    comment: comment,
    thread: head.commentThread,
    task: task != null,
  );
}
