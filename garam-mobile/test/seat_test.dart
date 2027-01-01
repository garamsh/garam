import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/inbox/inbox_sections.dart';
import 'package:garam_mobile/inbox/line_actions.dart';
import 'package:garam_mobile/seats/seat_rows.dart';
import 'package:garam_mobile/seats/seats_port.dart';
import 'package:garam_mobile/tasks/task_sheets.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_inbox.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_seats.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';
import 'pumped_app.dart';
import 'scripted_host.dart';

const _subject = "지수님이 '고객 응대' 자리를 신청했습니다";

final _request = SeatWait(
  seat: 'grn:seoum/iam/seat/9a',
  org: 'seoum',
  orgName: '세움 개발팀',
  stand: SeatStand.request,
  name: '정산',
  at: demoNow,
);

Future<void> _open(WidgetTester tester, FakeSeats seats, String line) async {
  usePhone(tester);
  await tester.pumpWidget(
    GaramApp(
      host: ScriptedHost(const [], home: const HostHome()),
      lock: FakeLock(on: false),
      session: FakeSession(),
      cowork: FakeCowork(),
      tasks: FakeTasks(
        const TaskList(open: [], done: [], openCount: 0, doneCount: 0),
      ),
      inbox: FakeInbox(const InboxList()),
      seats: seats,
      startTab: AppTab.home,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  await tester.pumpAndSettle();
  await tester.tap(find.text(line));
  await tester.pumpAndSettle();
}

Finder _button(String label) => find.widgetWithText(InkWell, label);

Future<void> _press(WidgetTester tester, String label) async {
  await tester.ensureVisible(_button(label));
  await tester.tap(_button(label));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('an application is approved with the rights left on', (
    tester,
  ) async {
    final seats = FakeSeats();
    await _open(tester, seats, _subject);
    expect(find.textContaining('문의를 읽고'), findsOneWidget);
    await tester.ensureVisible(find.textContaining('응대 말'));
    expect(find.textContaining('응대 말 (보기)'), findsOneWidget);
    await tester.tap(find.textContaining('응대 말'));
    await tester.pump();
    final policy = tester.widget<SheetOption>(
      find.widgetWithText(SheetOption, '환불 승인   정책, 직접 적어야 합니다'),
    );
    expect(policy.onTap, isNull);
    expect(policy.chosen, isFalse);
    await _press(tester, '승인');
    expect(seats.answered.single.$3, ['r1']);
    // Answered, it waits no longer.
    expect(find.text(_subject), findsNothing);
  });

  testWidgets('unread rights stop an approval, not a refusal', (tester) async {
    final seats = FakeSeats(unreadRights: true);
    await _open(tester, seats, _subject);
    expect(find.text('권한 목록을 읽지 못해 승인할 수 없습니다.'), findsOneWidget);
    await _press(tester, '승인');
    expect(seats.answered, isEmpty);
    await _press(tester, '거절');
    expect(seats.answered.single.$1, 'decline');
  });

  testWidgets('a refused approval reads again and is not sent again', (
    tester,
  ) async {
    final seats = FakeSeats()..refuses = const SeatRefused();
    await _open(tester, seats, _subject);
    await tester.ensureVisible(find.textContaining('응대 말'));
    await tester.tap(find.textContaining('응대 말'));
    await _press(tester, '승인');
    expect(seats.answered, isEmpty);
    expect(find.text('하지 못했습니다. 다시 확인해 주세요.'), findsOneWidget);
    // What was taken off stays off.
    await _press(tester, '승인');
    expect(seats.answered.single.$3, ['r1']);
  });

  testWidgets("an older app's application says it gets no rights", (
    tester,
  ) async {
    final seats = FakeSeats(older: true);
    await _open(tester, seats, _subject);
    expect(find.textContaining('옛 버전 앱의 신청입니다'), findsOneWidget);
    expect(find.byType(SheetOption), findsNothing);
    await _press(tester, '승인');
    expect(seats.answered.single.$3, isNull);
  });

  testWidgets('a request is only declined here', (tester) async {
    final seats = FakeSeats(waits: [_request]);
    await _open(tester, seats, "세움 개발팀 조직이 '정산' 자리를 요청했습니다");
    expect(find.text('데스크톱 앱에서 수락해 주세요.'), findsOneWidget);
    expect(_button('승인'), findsNothing);
    await _press(tester, '거절');
    expect(seats.answered.single.$1, 'decline');
  });

  test('a seat garam has its own row of is listed once', () {
    final row = InboxRow(
      id: 'r',
      link: 'grn:seoum/iam/seat/4k7q2m',
      at: demoNow,
      what: InboxWhat.permission,
      turn: true,
    );
    final inbox = InboxList(rows: [row], yours: 1);
    final both = withSeats(inbox, [FakeSeats.application, _request])!;
    expect(both.rows.map((row) => row.id), ['r', 'seat:${_request.seat}']);
    expect(both.yours, 2);
    // Its line still opens the seat.
    expect(
      seatOf(InboxLine('k', [row]), [FakeSeats.application]),
      FakeSeats.application,
    );
    expect(turnCount(0, both, const []), 2);
  });

  test('an ended row of a seat does not stand for what waits on it', () {
    final row = InboxRow(
      id: 'r',
      link: _request.seat,
      at: demoNow,
      what: InboxWhat.permission,
      ended: true,
    );
    final both = withSeats(InboxList(rows: [row]), [_request])!;
    expect(both.rows.map((row) => row.id), ['r', 'seat:${_request.seat}']);
    expect(both.yours, 1);
  });

  test('a seat counts only in its organization', () {
    expect(withSeats(null, [_request], org: 'dami'), isNull);
    expect(withSeats(null, [_request], org: 'seoum')?.yours, 1);
  });

  test('a seat line is not put off or away', () {
    final rows = withSeats(null, [_request])!.rows;
    expect(actionsOf(InboxLine('k', rows), const [], demoNow), isEmpty);
  });

  test('an organization that was not read keeps its applications', () {
    final kept = keepUnread(
      SeatWaits([FakeSeats.application, _request]),
      const SeatWaits([], unread: {'seoum': '세움 개발팀'}),
    );
    expect(kept.list, [FakeSeats.application]);
  });
}
