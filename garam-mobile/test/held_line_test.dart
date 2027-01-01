import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/home/entry_row.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/tasks/org_filter.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_inbox.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';
import 'pumped_app.dart';
import 'scripted_host.dart';

InboxRow _row(String title, {String org = 'seum', bool turn = false}) =>
    InboxRow(
      id: title,
      link: 'grn:$org/iam/task/$title',
      at: demoNow,
      what: InboxWhat.assign,
      title: title,
      org: org,
      orgName: org == 'seum' ? '세움' : '다미',
      turn: turn,
      read: true,
    );

const _two = [
  TaskOrg(slug: 'dami', name: '다미'),
  TaskOrg(slug: 'seum', name: '세움'),
];

Future<void> _open(
  WidgetTester tester,
  FakeInbox inbox, {
  List<TaskOrg> orgs = const [TaskOrg(slug: 'seum', name: '세움')],
  HostPort? host,
}) async {
  usePhone(tester);
  await tester.pumpWidget(
    GaramApp(
      host: host ?? ScriptedHost(const [], home: const HostHome()),
      lock: FakeLock(on: false),
      session: FakeSession(),
      cowork: FakeCowork(),
      tasks: FakeTasks(
        const TaskList(open: [], done: [], openCount: 0, doneCount: 0),
      )..organizations = orgs,
      inbox: inbox,
      startTab: AppTab.home,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  await tester.pump(const Duration(milliseconds: 300));
}

FakeInbox _inbox() => FakeInbox(
  InboxList(
    yours: 2,
    rows: [
      _row('seum one', turn: true),
      _row('dami one', org: 'dami', turn: true),
      _row('read one'),
    ],
  ),
);

void main() {
  testWidgets('a held line offers what can be done, and does it', (
    tester,
  ) async {
    final inbox = _inbox();
    await _open(tester, inbox);
    await tester.longPress(find.text('read one'));
    await tester.pumpAndSettle();
    expect(find.text('다음 주에 다시 보기'), findsOneWidget);
    expect(find.text('읽지 않음으로 표시'), findsOneWidget);
    await tester.tap(find.text('완료로 옮기기'));
    await tester.pumpAndSettle();
    expect(inbox.asked.single.$2, 'done');
    expect(inbox.asked.single.$1, ['read one']);
  });

  testWidgets('what did not go is said, and why', (tester) async {
    final inbox = _inbox()..refuses = const InboxUnchanged(moving: true);
    await _open(tester, inbox);
    await tester.longPress(find.text('read one'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('내일 다시 보기'));
    await tester.pumpAndSettle();
    expect(find.text('태스크를 옮기는 중이니 잠시 뒤 다시 해 주세요.'), findsOneWidget);
    expect(inbox.asked, isEmpty);
  });

  testWidgets('a screen reader calls the same from the row', (tester) async {
    final semantics = tester.ensureSemantics();
    final inbox = _inbox();
    await _open(tester, inbox);
    final node = tester.getSemantics(
      find.bySemanticsLabel(RegExp('^read one,')),
    );
    final ids = node.getSemanticsData().customSemanticsActionIds!;
    final done = ids.firstWhere(
      (id) => CustomSemanticsAction.getAction(id)!.label == '완료로 옮기기',
    );
    node.owner!.performAction(node.id, SemanticsAction.customAction, done);
    await tester.pumpAndSettle();
    expect(inbox.asked.single.$2, 'done');
    semantics.dispose();
  });

  testWidgets('with one organization there is nothing to choose', (
    tester,
  ) async {
    await _open(tester, _inbox());
    expect(find.byType(OrgChip), findsNothing);
  });

  testWidgets('one organization is looked at alone, and all again', (
    tester,
  ) async {
    await _open(tester, _inbox(), orgs: _two);
    await tester.tap(
      find.descendant(of: find.byType(OrgChip), matching: find.byType(InkWell)),
    );
    await tester.pumpAndSettle();
    // How many wait in each.
    expect(find.widgetWithText(InkWell, '다미'), findsWidgets);
    await tester.tap(find.widgetWithText(InkWell, '다미').last);
    await tester.pumpAndSettle();
    expect(find.text('dami one'), findsOneWidget);
    expect(find.text('seum one'), findsNothing);
    expect(find.text('read one'), findsNothing);
    await tester.tap(
      find.descendant(of: find.byType(OrgChip), matching: find.byType(InkWell)),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('모든 조직'));
    await tester.pumpAndSettle();
    expect(find.text('seum one'), findsOneWidget);
  });

  testWidgets('what waits on a PC is of no organization', (tester) async {
    await _open(tester, _inbox(), orgs: _two, host: FakeHost());
    expect(find.byType(EntryRow), findsWidgets);
    await tester.tap(
      find.descendant(of: find.byType(OrgChip), matching: find.byType(InkWell)),
    );
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    await tester.tap(find.widgetWithText(InkWell, '다미').last);
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.byType(EntryRow), findsNothing);
  });
}
