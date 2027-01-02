import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/lock_gate.dart';
import 'package:garam_mobile/chat/chat_list_screen.dart';
import 'package:garam_mobile/chat/chat_row.dart';
import 'package:garam_mobile/chat/chat_screen.dart';
import 'package:garam_mobile/chat/org_chats_port.dart';
import 'package:garam_mobile/host/host_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_org_chats.dart';
import '../demo/fake_session.dart';
import 'pumped_app.dart';

Future<void> _pump(WidgetTester tester) =>
    tester.pump(const Duration(milliseconds: 400));

void main() {
  testWidgets('an organization\'s bot is in the list and answers there', (
    tester,
  ) async {
    usePhone(tester);
    await tester.pumpWidget(
      GaramApp(
        host: FakeHost(),
        lock: FakeLock(on: false),
        session: FakeSession(),
        cowork: FakeCowork(),
        orgChats: FakeOrgChats(),
        startTab: AppTab.chat,
        locale: const Locale('ko'),
        now: () => demoNow,
      ),
    );
    await _pump(tester);

    expect(find.bySemanticsLabel(RegExp('배포 봇, 대한상사')), findsOneWidget);
    await tester.tap(find.text('배포 봇'));
    await _pump(tester);
    await _pump(tester);
    expect(find.text('어제 배포한 판에 남은 문제 있어?'), findsOneWidget);

    await tester.enterText(find.byType(TextField), '고마워');
    await _pump(tester);
    await tester.testTextInput.receiveAction(TextInputAction.send);
    await _pump(tester);

    expect(find.text('고마워'), findsWidgets);
  });

  testWidgets('what could not be read is said over an empty list', (
    tester,
  ) async {
    usePhone(tester);
    await tester.pumpWidget(
      appOn(
        Scaffold(
          body: ChatListScreen(
            chats: const HostChats([]),
            organizations: const OrgChatList([], unread: ['대한상사']),
            now: () => demoNow,
            scroll: ScrollController(),
            onOpen: (_) {},
          ),
        ),
      ),
    );

    expect(find.textContaining('대한상사'), findsOneWidget);
    expect(find.byType(ChatRow), findsNothing);
  });

  testWidgets('the lock drops what garam said', (tester) async {
    usePhone(tester);
    Widget screen({required bool shut}) => appOn(
      LockShut(
        shut: shut,
        child: ChatScreen(
          host: _orgChats,
          chatId: 'org:grn:daehan/iam/bot/release',
          now: () => demoNow,
          onOpenSend: (_) {},
          onHome: () {},
        ),
      ),
    );
    await tester.pumpWidget(screen(shut: false));
    await _pump(tester);
    expect(find.text('어제 배포한 판에 남은 문제 있어?'), findsOneWidget);

    await tester.pumpWidget(screen(shut: true));
    await _pump(tester);

    expect(find.text('어제 배포한 판에 남은 문제 있어?'), findsNothing);
  });
}

final _orgChats = FakeOrgChats();
