import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/inbox/inbox_sections.dart';
import 'package:garam_mobile/inbox/line_actions.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

final _now = DateTime(2027, 1, 1, 14);

InboxRow _row({
  bool read = true,
  bool asks = false,
  DateTime? later,
  String link = 'grn:seum/iam/task/t',
}) => InboxRow(
  id: 'r',
  link: link,
  at: _now,
  what: InboxWhat.assign,
  read: read,
  asks: asks,
  later: later,
);

TaskSummary get _mine => TaskSummary(
  org: 'seum',
  id: 't',
  title: 't',
  who: const TaskPerson('샘'),
  requester: const TaskPerson('이지민'),
  orgName: '세움',
  at: _now,
  stage: TaskStage.doing,
);

List<LineAction> _of(InboxRow row, [List<TaskSummary> mine = const []]) =>
    actionsOf(InboxLine('k', [row]), mine, _now);

void main() {
  test('a line is put off, away, or marked unread', () {
    expect(_of(_row()), [
      LineAction.tomorrow,
      LineAction.nextWeek,
      LineAction.done,
      LineAction.unread,
    ]);
    expect(_of(_row(later: _now.add(const Duration(hours: 1)))), [
      LineAction.now,
      LineAction.done,
      LineAction.unread,
    ]);
    // A time that has passed is no longer put off.
    expect(
      _of(_row(later: _now.subtract(const Duration(hours: 1)))).first,
      LineAction.tomorrow,
    );
    expect(_of(_row(read: false)), isNot(contains(LineAction.unread)));
  });

  test('what is open or still the person\'s is not put away', () {
    expect(_of(_row(asks: true)), isNot(contains(LineAction.done)));
    expect(_of(_row(), [_mine]), isNot(contains(LineAction.done)));
  });

  test('later is nine the next morning, or the Monday that follows', () {
    expect(tomorrowMorning(_now), DateTime(2027, 1, 2, 9));
    // 2027-01-01 is a Friday, the 3rd a Sunday and the 4th a Monday.
    expect(nextMonday(_now), DateTime(2027, 1, 4, 9));
    expect(nextMonday(DateTime(2027, 1, 3, 23)), DateTime(2027, 1, 4, 9));
    expect(nextMonday(DateTime(2027, 1, 4, 1)), DateTime(2027, 1, 11, 9));
  });
}
