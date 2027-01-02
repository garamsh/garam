import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/lock_gate.dart';
import 'package:garam_mobile/chat/chat_list_screen.dart';
import 'package:garam_mobile/chat/chat_row.dart';
import 'package:garam_mobile/chat/card_line.dart';
import 'package:garam_mobile/chat/chat_screen.dart';
import 'package:garam_mobile/chat/reply.dart';
import 'package:garam_mobile/chat/org_chats_port.dart';
import 'package:garam_mobile/chat/steps_sheet.dart';
import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/home/hidden_marks.dart';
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
    await tester.tap(find.bySemanticsLabel('보내기'));
    await _pump(tester);
    await _pump(tester);

    expect(find.text('고마워'), findsOneWidget);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      '',
    );
  });

  testWidgets('a swipe or the system goes back from an organization\'s chat', (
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
    await tester.tap(find.text('배포 봇'));
    await _pump(tester);
    await _pump(tester);
    // The iPhone's page is in only after half a second.
    await _pump(tester);
    expect(find.byType(ChatScreen), findsOneWidget);

    if (defaultTargetPlatform == TargetPlatform.iOS) {
      final swipe = await tester.startGesture(const Offset(5, 400));
      for (var i = 0; i < 10; i++) {
        await swipe.moveBy(const Offset(35, 0));
        await tester.pump(const Duration(milliseconds: 50));
      }
      await swipe.up();
    } else {
      await tester.binding.handlePopRoute();
    }
    for (var i = 0; i < 4; i++) {
      await _pump(tester);
    }

    expect(find.byType(ChatScreen), findsNothing);
    expect(find.text('배포 봇'), findsOneWidget);
  }, variant: TargetPlatformVariant.mobile());

  testWidgets('organization rows come late and move no row read', (
    tester,
  ) async {
    usePhone(tester);
    ChatSummary chat(String id, DateTime at) => ChatSummary(
      id: id,
      botName: id,
      look: const BotLook(BotColor.teal),
      state: BotState.idle,
      space: const Personal(),
      latest: const LatestMessage(''),
      at: at,
    );
    final scroll = ScrollController();
    Widget list(ChatList? chats, OrgChatList? theirs) => appOn(
      Scaffold(
        body: ChatListScreen(
          chats: chats,
          organizations: theirs,
          scroll: scroll,
          now: () => demoNow,
          onOpen: (_) {},
          onOpenOrganization: (_) {},
        ),
      ),
    );
    final mine = HostChats([
      for (var i = 0; i < 30; i++)
        chat('pc$i', demoNow.subtract(Duration(days: 1, minutes: i))),
    ]);
    // Newer than every row of the PC, and one organization unread.
    final theirs = OrgChatList([chat('org', demoNow)], unread: ['대한']);

    await tester.pumpWidget(list(null, theirs));
    expect(find.byType(ChatRow), findsNothing);

    await tester.pumpWidget(list(mine, null));
    scroll.jumpTo(300);
    await tester.pump();
    final before = tester.getRect(find.text('pc8'));

    await tester.pumpWidget(list(mine, theirs));

    expect(tester.getRect(find.text('pc8')), before);
    scroll.jumpTo(scroll.position.maxScrollExtent);
    await tester.pump();
    expect(find.text('org'), findsOneWidget);
    expect(
      tester.getTopLeft(find.text('org')).dy,
      greaterThan(tester.getTopLeft(find.text('pc29')).dy),
    );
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

  testWidgets('a work is stopped on its line, and send stays send', (
    tester,
  ) async {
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

    expect(find.bySemanticsLabel('보내기'), findsOneWidget);
    await tester.tap(find.bySemanticsLabel('멈추기'));
    await _pump(tester);

    expect(chats.stopped, ['m1']);
  });

  testWidgets('refused words say why and go back to the field', (tester) async {
    usePhone(tester);
    final chats = _Refusing();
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
    await tester.enterText(find.byType(TextField), '새 글');

    expect(find.text('너무 길어 보낼 수 없습니다'), findsOneWidget);
    await tester.tap(find.text('고치기'));
    await _pump(tester);

    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      '새 글\n긴 글',
    );
    expect(chats.taken, ['r']);
  });

  testWidgets('a bot\'s words on a card show their hidden characters', (
    tester,
  ) async {
    usePhone(tester);
    await tester.pumpWidget(
      appOn(
        const Scaffold(
          body: CardLineView(
            CardLine(
              'c',
              org: 'o',
              bot: 'b',
              card: 'c',
              text: 'a\u200Bb',
              waits: true,
            ),
            onOpen: null,
          ),
        ),
      ),
    );

    expect(find.text('a\u200Bb'), findsNothing);
    expect(find.text(seen('a\u200Bb')), findsOneWidget);
  });

  testWidgets('the list is read no more once the session\'s screens go', (
    tester,
  ) async {
    usePhone(tester);
    final chats = _Counting();
    await tester.pumpWidget(
      GaramApp(
        host: FakeHost(),
        lock: FakeLock(on: false),
        session: FakeSession(),
        cowork: FakeCowork(),
        orgChats: chats,
        startTab: AppTab.chat,
        locale: const Locale('ko'),
        now: () => demoNow,
      ),
    );
    await _pump(tester);
    expect(chats.watched, 1);

    await tester.pumpWidget(const SizedBox());
    await _pump(tester);

    expect(chats.watched, 0);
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

    // Its mark begins where the bot's words do.
    expect(
      tester.getTopLeft(find.byType(CardLineView)).dx,
      tester.getTopLeft(find.byType(ReplyView)).dx,
    );
    await tester.tap(find.text('지금 배포할까요?'));

    expect(opened, same(line));
  });

  testWidgets('words stay as a notice comes and over going back', (
    tester,
  ) async {
    usePhone(tester);
    final chats = _Noting();
    final drafts = <String, String>{};
    Widget screen(Key key) => appOn(
      ChatScreen(
        key: key,
        host: chats,
        chatId: 'org:grn:daehan/iam/bot/release',
        drafts: drafts,
        now: () => demoNow,
        onOpenSend: (_) {},
        onHome: () {},
      ),
    );
    await tester.pumpWidget(screen(const ValueKey(1)));
    await _pump(tester);
    await tester.enterText(find.byType(TextField), '쓰던 글');

    chats.note(ChatNote.unreached);
    await _pump(tester);

    expect(find.text('쓰던 글'), findsOneWidget);
    // The same field, still typed in.
    final field = tester.state<EditableTextState>(find.byType(EditableText));
    expect(field.widget.focusNode.hasFocus, isTrue);

    await tester.pumpWidget(screen(const ValueKey(2)));
    await _pump(tester);
    expect(find.text('쓰던 글'), findsOneWidget);
  });

  testWidgets('the keyboard hides neither the field nor send', (tester) async {
    usePhone(tester, textScale: 2);
    tester.view.viewInsets = const FakeViewPadding(bottom: 600);
    final chats = _Noting();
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
    chats.note(ChatNote.botNotResponding);
    await _pump(tester);

    // 844 high, with the keyboard over the lower 300.
    expect(
      tester.getRect(find.byType(TextField)).bottom,
      lessThanOrEqualTo(544),
    );
    expect(
      tester.getRect(find.bySemanticsLabel('보내기')).bottom,
      lessThanOrEqualTo(544),
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('long names and many rows break no line', (tester) async {
    usePhone(tester, textScale: 2);
    final name = '아주 긴 이름의 배포 담당 봇 ' * 6;
    await tester.pumpWidget(
      appOn(
        Scaffold(
          body: ChatListScreen(
            chats: const HostChats([]),
            organizations: OrgChatList(
              [
                for (var i = 0; i < 300; i++)
                  ChatSummary(
                    id: 'org:$i',
                    botName: name,
                    chatName: name,
                    look: const BotLook(BotColor.teal),
                    state: BotState.idle,
                    space: Organization(name),
                    latest: LatestMessage(name),
                    at: demoNow,
                  ),
              ],
              unread: [name, name],
            ),
            scroll: ScrollController(),
            now: () => demoNow,
            onOpen: (_) {},
          ),
        ),
      ),
    );

    expect(tester.takeException(), isNull);
    expect(find.byType(ChatRow).evaluate().length, lessThan(30));

    // With no row at all, what was not read still fits.
    await tester.pumpWidget(
      appOn(
        Scaffold(
          body: ChatListScreen(
            chats: const HostChats([]),
            organizations: OrgChatList(
              const [],
              unread: [for (var i = 0; i < 9; i++) name],
            ),
            scroll: ScrollController(),
            now: () => demoNow,
            onOpen: (_) {},
          ),
        ),
      ),
    );
    expect(tester.takeException(), isNull);
    expect(find.byType(Scrollable), findsOneWidget);
  });

  testWidgets('a chat and a list garam is asked for say they load', (
    tester,
  ) async {
    usePhone(tester);
    await tester.pumpWidget(
      appOn(
        Scaffold(
          body: ChatListScreen(
            chats: const NoHost(),
            scroll: ScrollController(),
            now: () => demoNow,
            onOpen: (_) {},
            onOpenOrganization: (_) {},
          ),
        ),
      ),
    );
    expect(find.text('불러오는 중'), findsOneWidget);

    await tester.pumpWidget(
      appOn(
        ChatScreen(
          host: _Silent(),
          chatId: 'org:grn:daehan/iam/bot/release',
          now: () => demoNow,
          onOpenSend: (_) {},
          onHome: () {},
        ),
      ),
    );
    await _pump(tester);
    expect(find.text('불러오는 중'), findsOneWidget);
  });

  testWidgets('send and a stop are pressed over each platform\'s least', (
    tester,
  ) async {
    usePhone(tester);
    await tester.pumpWidget(
      appOn(
        ChatScreen(
          host: _Working(),
          chatId: 'org:grn:daehan/iam/bot/release',
          now: () => demoNow,
          onOpenSend: (_) {},
          onHome: () {},
        ),
      ),
    );
    await _pump(tester);

    final send = tester.getSize(find.bySemanticsLabel('보내기'));
    expect(
      send.shortestSide,
      defaultTargetPlatform == TargetPlatform.android ? 48 : 44,
    );
    final stop = tester.getSize(find.bySemanticsLabel('멈추기'));
    expect(stop.shortestSide, greaterThanOrEqualTo(48));
  }, variant: TargetPlatformVariant.mobile());
}

final _orgChats = FakeOrgChats();

class _Silent extends FakeOrgChats {
  @override
  Stream<Chat> watchChat(String chatId) => StreamController<Chat>().stream;
}

class _Noting extends FakeOrgChats {
  final _out = StreamController<Chat>.broadcast();
  Chat? _chat;

  @override
  Stream<Chat> watchChat(String chatId) => Stream.multi((out) {
    final first = super.watchChat(chatId).listen((chat) {
      out.add(_chat = chat);
    });
    final later = _out.stream.listen(out.add);
    out.onCancel = () {
      first.cancel();
      later.cancel();
    };
  });

  void note(ChatNote note) {
    final chat = _chat!;
    _out.add(
      Chat(
        botName: chat.botName,
        look: chat.look,
        state: chat.state,
        space: chat.space,
        pc: '',
        pcOn: true,
        entries: chat.entries,
        note: note,
      ),
    );
  }
}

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
  final stopped = <String>[];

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
          entries: [
            ...chat.entries,
            const WorkLine('w', work: 'm1', state: WorkState.running, steps: 1),
          ],
        ),
      );

  @override
  Future<void> stop(String chatId, String workId) async => stopped.add(workId);

  @override
  Stream<List<WorkStep>> watchSteps(String chatId, String workId) =>
      Stream.value(const [
        WorkStep(id: 's1', title: 'Read the log', state: StepStatus.done),
      ]);
}

class _Refusing extends FakeOrgChats {
  final taken = <String>[];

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
          entries: const [
            OwnerWords(
              'r',
              '긴 글',
              delivery: Delivery.refused,
              refusal: WordsRefusal.tooLong,
            ),
          ],
        ),
      );

  @override
  Future<void> takeBack(String chatId, String wordsId) async =>
      taken.add(wordsId);
}

class _Counting extends FakeOrgChats {
  var watched = 0;

  @override
  Stream<OrgChatList> watchChats() {
    final out = StreamController<OrgChatList>.broadcast(
      onListen: () => watched++,
      onCancel: () => watched--,
    );
    return out.stream;
  }
}
