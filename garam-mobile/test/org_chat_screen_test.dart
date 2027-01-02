import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/lock_gate.dart';
import 'package:garam_mobile/chat/chat_list_screen.dart';
import 'package:garam_mobile/chat/chat_row.dart';
import 'package:garam_mobile/chat/chat_screen.dart';
import 'package:garam_mobile/chat/org_chats_port.dart';
import 'package:garam_mobile/chat/steps_sheet.dart';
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

  testWidgets('the lock drops the steps garam sent', (tester) async {
    usePhone(tester);
    final chats = _Working();
    Widget sheet({required bool shut}) => appOn(
      LockShut(
        shut: shut,
        child: Scaffold(
          body: StepsSheet(host: chats, chatId: 'org:x', workId: 'm1'),
        ),
      ),
    );
    await tester.pumpWidget(sheet(shut: false));
    await _pump(tester);
    expect(find.text('Read the log'), findsOneWidget);

    await tester.pumpWidget(sheet(shut: true));
    await _pump(tester);

    expect(find.text('Read the log'), findsNothing);
  });

  testWidgets('the composer stops a bot that is answering', (tester) async {
    usePhone(tester);
    final chats = _Working();
    await tester.pumpWidget(
      appOn(
        ChatScreen(
          host: chats,
          chatId: 'org:grn:daehan/iam/bot/release',
          now: () => demoNow,
          onOpenSend: (_) {},
          onHome: () {},
        ),
      ),
    );
    await _pump(tester);

    await tester.tap(find.bySemanticsLabel('멈추기'));
    await _pump(tester);

    expect(chats.stops, 1);
  });

  testWidgets('a bot\'s question opens its card from the chat', (tester) async {
    usePhone(tester);
    const line = CardLine(
      'card:c1',
      org: 'daehan',
      bot: 'grn:daehan/iam/bot/release',
      card: 'c1',
      text: '지금 배포할까요?',
      waits: true,
    );
    CardLine? opened;
    await tester.pumpWidget(
      appOn(
        ChatScreen(
          host: _Asking(line),
          chatId: 'org:grn:daehan/iam/bot/release',
          now: () => demoNow,
          onOpenSend: (_) {},
          onHome: () {},
          onOpenCard: (_, card) => opened = card,
        ),
      ),
    );
    await _pump(tester);

    await tester.tap(find.text('지금 배포할까요?'));

    expect(opened, same(line));
  });
}

final _orgChats = FakeOrgChats();

class _Asking extends FakeOrgChats {
  _Asking(this.line);

  final CardLine line;

  @override
  Stream<Chat> watchChat(String chatId) => super
      .watchChat(chatId)
      .map(
        (chat) => Chat(
          botName: chat.botName,
          look: chat.look,
          state: chat.state,
          space: chat.space,
          pc: '',
          pcOn: true,
          entries: [...chat.entries, line],
        ),
      );
}

class _Working extends FakeOrgChats {
  var stops = 0;

  @override
  Stream<Chat> watchChat(String chatId) => super
      .watchChat(chatId)
      .map(
        (chat) => Chat(
          botName: chat.botName,
          look: chat.look,
          state: BotState.working,
          space: chat.space,
          pc: '',
          pcOn: true,
          entries: chat.entries,
        ),
      );

  @override
  Future<void> stop(String chatId) async => stops += 1;

  @override
  Stream<List<WorkStep>> watchSteps(String chatId, String workId) =>
      Stream.value(const [
        WorkStep(id: 's1', title: 'Read the log', state: StepStatus.done),
      ]);
}
