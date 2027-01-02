import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/chat/chat_list_screen.dart';
import 'package:garam_mobile/chat/org_chats_port.dart';
import 'package:garam_mobile/chat/chat_row.dart';
import 'package:garam_mobile/design/bot_avatar.dart';
import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/unlinked_host.dart';

import '../demo/fake_host.dart';
import 'pumped_app.dart';

class _Many extends UnlinkedHost {
  const _Many();

  @override
  Stream<ChatList> watchChats() => Stream.value(
    HostChats([
      for (var i = 0; i < 1000; i++)
        ChatSummary(
          id: '$i',
          botName: 'bot $i',
          look: const BotLook(BotColor.teal),
          state: BotState.idle,
          space: const Organization('가람'),
          latest: const LatestMessage('done'),
          at: demoNow,
        ),
    ]),
  );
}

class _Two extends UnlinkedHost {
  const _Two();

  @override
  Stream<ChatList> watchChats() => Stream.value(
    HostChats([
      for (final own in [null, 'lunch'])
        ChatSummary(
          id: own ?? 'first',
          botName: 'Mira',
          chatName: own,
          look: const BotLook(BotColor.teal),
          state: BotState.idle,
          space: const Organization('가람'),
          latest: const LatestMessage('done'),
          at: demoNow,
        ),
    ]),
  );
}

void main() {
  testWidgets('with no PC, the way to link one stands under the '
      'organizations’ bots', (tester) async {
    usePhone(tester);
    Future<void> show(List<ChatSummary> theirs) => tester.pumpWidget(
      appOn(
        Material(
          child: ChatListScreen(
            chats: const NoHost(),
            now: () => demoNow,
            scroll: ScrollController(),
            onOpen: (_) {},
            organizations: OrgChatList(theirs),
            onOpenOrganization: (_) {},
            linkPrompt: const Text('PC 연결'),
          ),
        ),
      ),
    );

    await show(const []);
    expect(find.text('PC 연결'), findsOneWidget);

    await show([
      ChatSummary(
        id: 'o',
        botName: '회사 봇',
        look: const BotLook(BotColor.teal),
        state: BotState.idle,
        space: const Organization('가람'),
        latest: const LatestMessage('안녕'),
        at: demoNow,
      ),
    ]);
    await tester.pump();
    expect(find.text('회사 봇'), findsOneWidget);
    expect(
      tester.getTopLeft(find.text('PC 연결')).dy,
      greaterThan(tester.getTopLeft(find.text('회사 봇')).dy),
    );
  });

  testWidgets('a bot’s further chat is listed by its own name too', (
    tester,
  ) async {
    usePhone(tester);
    await pumpApp(tester, host: const _Two(), startTab: AppTab.chat);
    expect(find.text('Mira'), findsOneWidget);
    expect(find.text('Mira · lunch'), findsOneWidget);
  });

  testWidgets('a long list builds only the rows near the screen', (
    tester,
  ) async {
    usePhone(tester);
    await pumpApp(tester, host: const _Many(), startTab: AppTab.chat);
    expect(tester.widgetList(find.byType(ChatRow)).length, lessThan(30));
  });

  testWidgets('a row is read as one, a waiting question said', (tester) async {
    usePhone(tester);
    final semantics = tester.ensureSemantics();
    await pumpApp(tester, startTab: AppTab.chat);
    expect(
      find.bySemanticsLabel('진, 가람, 작업 중, 14:31, 답을 기다립니다, 재시도 간격을 정해 주세요'),
      findsOneWidget,
    );
    semantics.dispose();
  });

  testWidgets('a time is today’s clock, yesterday or a date', (tester) async {
    usePhone(tester);
    await pumpApp(tester, startTab: AppTab.chat);
    expect(find.text('14:40'), findsOneWidget);
    expect(find.text('어제'), findsWidgets);
  });

  test('a bot is drawn from its body and what it wears', () {
    expect(botLayers(const BotLook(BotColor.lime, head: BotHeadwear.cap)), [
      'assets/bot-characters/body/body-lime.webp',
      'assets/bot-characters/parts/head-cap.webp',
    ]);
  });

  testWidgets('every layer of the character kit is in the app', (tester) async {
    final looks = [
      for (final color in BotColor.values) BotLook(color),
      for (final face in BotFace.values) BotLook(BotColor.lime, face: face),
      for (final head in BotHeadwear.values) BotLook(BotColor.lime, head: head),
      for (final tool in BotTool.values) BotLook(BotColor.lime, tool: tool),
    ];
    await tester.runAsync(() async {
      for (final layer in looks.expand(botLayers)) {
        final data = await rootBundle.load(layer);
        expect(data.lengthInBytes, greaterThan(0), reason: layer);
      }
    });
  });
}
