import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/inbox/inbox_sections.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

final _now = DateTime(2027, 1, 1, 15);

InboxRow _row(
  String id,
  String thing, {
  bool turn = false,
  bool asks = false,
  bool settled = false,
  DateTime? later,
  int minutes = 0,
}) => InboxRow(
  id: id,
  link: 'grn:o/iam/task/$thing#$id',
  at: _now.subtract(Duration(minutes: minutes)),
  what: asks ? InboxWhat.ask : InboxWhat.comment,
  turn: turn,
  asks: asks,
  settled: settled,
  later: later,
);

TaskSummary _task(String id) => TaskSummary(
  org: 'o',
  id: id,
  title: id,
  who: const TaskPerson('샘'),
  requester: const TaskPerson('이지민'),
  orgName: '세움',
  at: _now,
  stage: TaskStage.doing,
  inTurn: true,
  asks: false,
);

void main() {
  test('the rows of a thing are one line, two questions are two', () {
    final lines = linesOf([
      _row('1', 'a', minutes: 9),
      _row('2', 'a', asks: true, minutes: 5),
      _row('3', 'a'),
      _row('4', 'b', asks: true),
      _row('5', 'b', asks: true, minutes: 1),
    ]);
    expect(lines, hasLength(3));
    final a = lines.firstWhere((line) => line.head.thing.endsWith('/a'));
    expect([for (final row in a.rows) row.id], ['1', '2', '3']);
    expect(a.head.id, '2', reason: 'the open question heads it');
  });

  test('a task with a row is listed once, by the row', () {
    final sections = sectionsOf(
      [_row('1', 'a'), _row('2', 'b', turn: true), _row('3', 'c')],
      [_task('a'), _task('d')],
      _now,
    );
    expect([for (final line in sections.yours) line.head.id], ['1', '2']);
    expect([for (final line in sections.news) line.head.id], ['3']);
    expect([for (final task in sections.tasks) task.id], ['d']);
  });

  test('what was settled is gone, and what was put off does not wait', () {
    final later = _now.add(const Duration(hours: 1));
    final sections = sectionsOf(
      [_row('1', 'a', settled: true), _row('2', 'b', turn: true, later: later)],
      [_task('b')],
      _now,
    );
    expect(sections.yours, isEmpty);
    expect(sections.tasks, isEmpty);
    expect([for (final line in sections.news) line.head.id], ['2']);
  });

  test('garam\'s count is said, and tasks counted where it has none', () {
    final inbox = InboxList(rows: [_row('1', 'a', turn: true)], yours: 5);
    expect(turnCount(2, inbox, [_task('a'), _task('b')]), 2 + 5);
    expect(turnCount(0, null, [_task('a')]), 1);
    const unread = InboxList(yours: 1, counted: false);
    expect(turnCount(0, unread, [_task('a')]), 2);
  });

  test('a line of a task that can be read opens it', () {
    InboxLine line(String link, {String title = '제목'}) => InboxLine('k', [
      InboxRow(
        id: '1',
        link: link,
        title: title,
        at: _now,
        what: InboxWhat.progress,
        turn: false,
        asks: false,
        settled: false,
      ),
    ]);
    expect(taskOf(line('grn:o/iam/task/t#x')), (org: 'o', id: 't'));
    expect(taskOf(line('grn:o/iam/task/t', title: '')), isNull);
    expect(taskOf(line('grn:o/iam/document/p')), isNull);
  });
}
