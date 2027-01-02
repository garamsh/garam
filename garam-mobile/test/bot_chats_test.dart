import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/chat/bot_chats_screen.dart';
import 'package:garam_mobile/chat/chat_menu.dart';
import 'package:garam_mobile/chat/chat_row.dart';
import 'package:garam_mobile/host/bot_chat.dart';
import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/host_port.dart';

import 'pumped_app.dart';

final _now = DateTime(2027, 1, 2, 14, 41);

final _chat = BotChat(
  id: 'trip',
  name: '여행 숙소 비교',
  line: '세 곳을 표로 정리했습니다.',
  at: _now,
  mark: ChatMark.yours,
);

Widget _screen({
  void Function(String)? onOpen,
  void Function(BotChat, ChatAction)? onMenu,
  VoidCallback? onArchived,
  bool archived = false,
}) => appOn(
  BotChatsScreen(
    botName: '로아',
    look: const BotLook(BotColor.lime),
    state: BotState.idle,
    space: const Personal(),
    chats: [_chat],
    now: () => _now,
    onOpen: onOpen ?? (_) {},
    onMenu: onMenu ?? (_, _) {},
    onNew: () {},
    archived: archived,
    archivedCount: 3,
    onArchived: onArchived,
  ),
);

void main() {
  testWidgets('a press opens a chat, and the archived are at the foot', (
    tester,
  ) async {
    usePhone(tester);
    final semantics = tester.ensureSemantics();
    String? opened;
    var archivedAsked = false;
    await tester.pumpWidget(
      _screen(
        onOpen: (id) => opened = id,
        onArchived: () => archivedAsked = true,
      ),
    );

    expect(
      find.bySemanticsLabel('여행 숙소 비교, 내 답을 기다림, 14:41, 세 곳을 표로 정리했습니다.'),
      findsOneWidget,
    );
    await tester.tap(find.text('여행 숙소 비교'));
    await tester.tap(find.text('보관한 채팅 3개'));

    expect(opened, 'trip');
    expect(archivedAsked, isTrue);
    semantics.dispose();
  });

  testWidgets('holding a chat opens its menu, which answers the choice', (
    tester,
  ) async {
    usePhone(tester);
    final chosen = <ChatAction>[];
    await tester.pumpWidget(_screen(onMenu: (_, action) => chosen.add(action)));

    for (final label in ['이름 바꾸기', '보관', '삭제']) {
      await tester.longPress(find.text('여행 숙소 비교'));
      await tester.pumpAndSettle();
      await tester.tap(find.text(label));
      await tester.pumpAndSettle();
    }

    expect(chosen, [ChatAction.rename, ChatAction.archive, ChatAction.delete]);
  });

  testWidgets('an archived chat can be brought back', (tester) async {
    usePhone(tester);
    final chosen = <ChatAction>[];
    await tester.pumpWidget(
      _screen(archived: true, onMenu: (_, action) => chosen.add(action)),
    );

    await tester.longPress(find.text('여행 숙소 비교'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('보관 해제'));
    await tester.pumpAndSettle();

    expect(chosen, [ChatAction.unarchive]);
    expect(find.text('보관한 채팅 3개'), findsNothing);
  });

  testWidgets('a bot with several chats names one and counts them', (
    tester,
  ) async {
    usePhone(tester);
    await tester.pumpWidget(
      appOn(
        Scaffold(
          body: ChatRow(
            ChatSummary(
              id: 'loa',
              botName: '로아',
              look: const BotLook(BotColor.lime),
              state: BotState.working,
              space: const Personal(),
              latest: const OpenQuestion('어느 쪽인가요?'),
              at: _now,
              several: const SeveralChats(
                count: 4,
                name: '12월 가계부',
                mark: ChatMark.yours,
              ),
            ),
            now: () => _now,
            onOpen: () {},
          ),
        ),
      ),
    );

    expect(find.text('12월 가계부'), findsOneWidget);
    expect(find.text('채팅 4개'), findsOneWidget);
    expect(find.text('어느 쪽인가요?'), findsNothing);
  });
}
