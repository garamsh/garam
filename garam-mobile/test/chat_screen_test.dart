import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/design/theme.dart';
import 'package:garam_mobile/design/icons.dart';
import 'package:garam_mobile/design/bot_avatar.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/chat/chat_row.dart';
import 'package:garam_mobile/chat/chat_screen.dart';
import 'package:garam_mobile/chat/owner_words.dart';
import 'package:garam_mobile/chat/reply.dart';
import 'package:garam_mobile/chat/send_line.dart';
import 'package:garam_mobile/chat/work_line.dart';
import 'package:garam_mobile/host/host_port.dart';

import '../demo/fake_host.dart';
import 'pumped_app.dart';
import 'scripted_host.dart';

Future<void> _open(
  WidgetTester tester,
  HostPort host, {
  String chatId = 'c',
  List<String>? led,
}) async {
  await tester.pumpWidget(const SizedBox());
  await tester.pumpWidget(
    appOn(
      ChatScreen(
        host: host,
        chatId: chatId,
        now: () => demoNow,
        onOpenSend: (card) => led?.add('send $card'),
        onHome: () => led?.add('home'),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

List<ChatEntry> _talk(int count) => [
  for (var i = 0; i < count; i++) OwnerWords('$i', 'words $i'),
];

ScrollPosition _position(WidgetTester tester) => tester
    .widget<CustomScrollView>(find.byType(CustomScrollView))
    .controller!
    .position;

void main() {
  testWidgets('a row opens its chat, and back returns to the list', (
    tester,
  ) async {
    usePhone(tester);
    await pumpApp(tester, startTab: AppTab.chat);
    await tester.tap(find.byType(ChatRow).first);
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.byType(ChatScreen), findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.byType(ChatScreen), findsNothing);
    expect(find.byType(ChatRow), findsWidgets);
  });

  testWidgets('a chat opens at its end and builds only what is near', (
    tester,
  ) async {
    usePhone(tester);
    await _open(tester, ScriptedHost(_talk(1000)));
    expect(find.text('words 999'), findsOneWidget);
    expect(tester.widgetList(find.byType(OwnerWordsView)).length, lessThan(40));
  });

  testWidgets('what is read on the PC alone is said to be there', (
    tester,
  ) async {
    usePhone(tester);
    await _open(tester, ScriptedHost(const [StaysOnHost('line 1')]));
    expect(find.text('PC에서만 볼 수 있는 대화가 있습니다'), findsOneWidget);
  });

  testWidgets('a work shows its steps, and a step what it put out', (
    tester,
  ) async {
    usePhone(tester);
    await _open(tester, FakeHost(), chatId: demoChats.first.id);
    expect(find.text('작업 4개'), findsOneWidget);
    expect(find.text('1분 20초'), findsOneWidget);

    await tester.tap(find.text('작업 4개'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('작업 기록'), findsOneWidget);
    expect(find.text('결제 기록 읽기'), findsOneWidget);
    expect(find.text('287'), findsNothing);

    await tester.tap(find.text('결제 기록 읽기'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('287'), findsOneWidget);
  });

  Future<void> openSteps(WidgetTester tester) async {
    await _open(tester, FakeHost(), chatId: demoChats.first.id);
    await tester.tap(find.text('작업 4개'));
    // A step in hand turns for as long as it is shown.
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
  }

  Finder stepRow(String title) =>
      find.ancestor(of: find.text(title), matching: find.byType(InkWell)).first;

  Finder markOf(String title) =>
      find.descendant(of: stepRow(title), matching: find.byType(Line));

  testWidgets('a step says how it stands and how long it took', (tester) async {
    usePhone(tester);
    await openSteps(tester);
    final palette = paletteOf(tester.element(find.text('작업 기록')));

    final failed = tester.widget<Line>(markOf('시험 돌리기'));
    expect(failed.color, palette.danger);
    expect(
      tester.widget<Line>(markOf('결제 기록 읽기')).color,
      palette.mutedForeground,
    );
    expect(find.bySemanticsLabel(RegExp('^시험 돌리기, .*실패')), findsOneWidget);
    expect(find.bySemanticsLabel(RegExp(r', 1분 5초$')), findsOneWidget);
    final running = stepRow('다시 시험 돌리기');
    expect(
      find.descendant(of: running, matching: find.byType(WorkingRing)),
      findsOneWidget,
    );
    expect(markOf('다시 시험 돌리기'), findsNothing);
    // The time is at the end of the line of the name, and there is
    // none where the PC told none.
    final title = tester.getRect(find.text('시험 돌리기'));
    final time = tester.getRect(find.text('1분 5초'));
    expect(time.left, greaterThanOrEqualTo(title.right));
    expect(time.center.dy, closeTo(title.center.dy, 2));
    expect(time.right, tester.getRect(stepRow('시험 돌리기')).right);
  });

  testWidgets('the mark of a step is on the first line of its name', (
    tester,
  ) async {
    usePhone(tester);
    await openSteps(tester);

    final mark = tester.getRect(markOf('결제 기록 읽기'));
    final title = tester.getRect(find.text('결제 기록 읽기'));
    expect(mark.height, 16);
    expect(mark.center.dy, closeTo(title.center.dy, 0.5));
  });

  testWidgets('at a large text the mark grows and the time goes under', (
    tester,
  ) async {
    usePhone(tester);
    await openSteps(tester);
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.platformDispatcher.clearAllTestValues);
    await tester.pump();

    final mark = tester.getRect(markOf('결제 기록 읽기'));
    final title = tester.getRect(find.text('결제 기록 읽기'));
    expect(mark.height, 32);
    // The first line of a name that may run to two.
    expect(mark.center.dy, closeTo(title.top + 15 * 2 * 1.5 / 2, 0.5));
    final time = tester.getRect(find.text('2초'));
    expect(time.top, title.bottom + 2);
    expect(time.left, title.left);
  });

  testWidgets('16 is between steps and 2 within one', (tester) async {
    usePhone(tester);
    await openSteps(tester);
    Rect text(String words) => tester.getRect(find.text(words));

    final command = find.textContaining('grep "payment failed"');
    expect(tester.getRect(command).top - text('결제 기록 읽기').bottom, 2);
    expect(text('결제사 공지 확인').top - tester.getRect(command).bottom, 16);

    await tester.tap(find.text('결제 기록 읽기'));
    await tester.pump(const Duration(seconds: 1));
    final output = tester.getRect(find.text('287'));
    expect(output.top - tester.getRect(command).bottom, 2);
    expect(text('결제사 공지 확인').top - output.bottom, 16);
  });

  testWidgets('the line of a work is 48 to press and 26 to see', (
    tester,
  ) async {
    usePhone(tester);
    await _open(tester, FakeHost(), chatId: demoChats.first.id);
    final line = tester.getRect(
      find.ancestor(of: find.text('작업 4개'), matching: find.byType(Row)).first,
    );
    final target = tester.getRect(find.byType(WorkLineView));
    final said = tester.getRect(
      find
          .ancestor(
            of: find.text('어제 결제 실패가 왜 늘었어?'),
            matching: find.byType(DecoratedBox),
          )
          .first,
    );
    final replies = [
      for (final reply in find.byType(ReplyView).evaluate())
        tester.getRect(find.byWidget(reply.widget)).top,
    ];

    expect(line.height, 26);
    expect(target.height, greaterThanOrEqualTo(48));
    expect(line.top - said.bottom, 16);
    // The reply starts where the line ends, as if it took no more room.
    expect(replies, contains(line.bottom));

    // The top and the bottom of the room are part of the button, the
    // bottom also under the reply drawn over it.
    for (final dy in [line.top - 15, line.bottom + 5]) {
      await tester.tapAt(Offset(line.center.dx, dy));
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      expect(find.text('작업 기록'), findsOneWidget);
      await tester.tapAt(const Offset(10, 10));
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      expect(find.text('작업 기록'), findsNothing);
    }
  });

  testWidgets('the steps are not offered while the PC is off', (tester) async {
    usePhone(tester);
    await _open(tester, FakeHost(pcOn: false), chatId: demoChats.first.id);

    await tester.tap(find.text('작업 4개'));
    await tester.pumpAndSettle();

    expect(find.text('작업 기록'), findsNothing);
  });

  testWidgets('a growing reply is followed only from the end', (tester) async {
    usePhone(tester);
    final host = ScriptedHost(_talk(40));
    await _open(tester, host);
    List<ChatEntry> writing(int lines) => [
      ..._talk(40),
      BotReply(
        'r',
        [for (var i = 0; i < lines; i++) 'line $i'].join('\n\n'),
        at: demoNow,
        writing: true,
      ),
    ];

    host.show(writing(30));
    await tester.pump();
    await tester.pump();
    expect(_position(tester).pixels, _position(tester).maxScrollExtent);

    await tester.drag(find.byType(CustomScrollView), const Offset(0, 500));
    await tester.pumpAndSettle();
    final read = _position(tester).pixels;
    final top = tester.getTopLeft(
      find.text('line 20', findRichText: true).first,
    );
    host.show(writing(60));
    await tester.pump();
    await tester.pump();
    expect(_position(tester).pixels, read);
    expect(
      tester.getTopLeft(find.text('line 20', findRichText: true).first),
      top,
    );
  });

  testWidgets('each state of sent words says where they are', (tester) async {
    usePhone(tester);
    final host = ScriptedHost([
      const OwnerWords('a', 'a', delivery: Delivery.sending),
      const OwnerWords('b', 'b', delivery: Delivery.held),
      const OwnerWords('c', 'c', delivery: Delivery.notDelivered),
      const OwnerWords('d', 'd', delivery: Delivery.takenBack),
      const OwnerWords('e', 'e'),
    ]);
    await _open(tester, host);
    for (final line in ['보내기를 기다립니다', 'PC가 켜지면 보냅니다', '전달 안 됨', '취소했습니다']) {
      expect(find.text(line), findsOneWidget);
    }
    // Words the PC has, and words taken back, offer nothing.
    expect(find.text('취소'), findsNWidgets(2));
    await tester.tap(find.text('PC가 켜지면 보냅니다'));
    await tester.tap(find.text('다시 보내기'));
    expect(host.asked, ['takeBack b', 'sendAgain c']);
  });

  testWidgets('a PC that is off is named under the bot', (tester) async {
    usePhone(tester);
    await _open(tester, ScriptedHost(_talk(1), pcOn: false));
    expect(find.text('샘의 PC 꺼짐'), findsOneWidget);
  });

  testWidgets('a PC to be added again takes no words', (tester) async {
    usePhone(tester);
    await _open(tester, ScriptedHost(_talk(1), pcOn: false, pcLost: true));

    expect(find.text('이 PC와 다시 연결해 주세요.'), findsOneWidget);
    expect(find.textContaining('PC에서 이 휴대폰을 뺀 뒤'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('sending clears the field and keeps the keyboard', (
    tester,
  ) async {
    usePhone(tester);
    final host = ScriptedHost(_talk(1));
    await _open(tester, host);
    expect(
      tester
          .widget<TextField>(find.byType(TextField))
          .enableIMEPersonalizedLearning,
      isFalse,
    );
    await tester.enterText(find.byType(TextField), '  안녕\n둘째 줄 ');
    await tester.pump();
    await tester.tap(find.bySemanticsLabel('보내기'));
    await tester.pump();
    expect(host.asked, ['send 안녕\n둘째 줄']);
    expect(tester.testTextInput.isVisible, isTrue);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      isEmpty,
    );
  });

  testWidgets('words the phone cannot take stay in the field', (tester) async {
    usePhone(tester);
    final host = ScriptedHost(_talk(1))..refusal = StateError('full');
    await _open(tester, host);
    await tester.enterText(find.byType(TextField), '안녕');
    await tester.pump();
    await tester.tap(find.bySemanticsLabel('보내기'));
    await tester.pump();
    expect(tester.takeException(), isStateError);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      '안녕',
    );
  });

  testWidgets('copy takes the reply, and only a finished one', (tester) async {
    usePhone(tester);
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.setData') {
          copied = (call.arguments as Map)['text'] as String;
        }
        return null;
      },
    );
    await _open(
      tester,
      ScriptedHost([
        BotReply('1', '**done**', at: demoNow),
        BotReply('2', 'more', at: demoNow, writing: true),
      ]),
    );
    expect(find.bySemanticsLabel('복사'), findsOneWidget);
    await tester.tap(find.bySemanticsLabel('복사'));
    expect(copied, '**done**');
  });

  testWidgets('a picture in a reply is not fetched', (tester) async {
    usePhone(tester);
    await _open(
      tester,
      ScriptedHost([
        BotReply('1', '![chart](https://example.invalid/a.png)', at: demoNow),
      ]),
    );
    expect(
      find.descendant(of: find.byType(ReplyView), matching: find.byType(Image)),
      findsNothing,
    );
    expect(find.text('chart'), findsOneWidget);
  });

  testWidgets('at the largest text the field stays on screen', (tester) async {
    usePhone(tester, textScale: 3.12);
    tester.view.viewInsets = const FakeViewPadding(bottom: 672);
    final host = FakeHost(pcOn: false);
    await host.send(demoChats.first.id, '네');
    await _open(tester, host, chatId: demoChats.first.id);
    await tester.enterText(find.byType(TextField), '여러 줄\n' * 8);
    await tester.pump();
    expect(tester.takeException(), isNull);
    expect(tester.getRect(find.byType(TextField)).bottom, lessThan(844 - 336));
  });

  testWidgets('what is before is read as the top is near', (tester) async {
    usePhone(tester);
    final host = ScriptedHost(_talk(40), older: More.there);
    await _open(tester, host);
    expect(host.asked, isEmpty);

    _position(tester).jumpTo(_position(tester).minScrollExtent);
    await tester.pump();

    expect(host.asked, contains('loadOlder'));
  });

  testWidgets('what goes above moves nothing that is read', (tester) async {
    usePhone(tester);
    final host = ScriptedHost(_talk(40), older: More.there);
    await _open(tester, host);
    final last = tester.getTopLeft(find.text('words 39'));

    host.show([
      for (var i = 0; i < 20; i++) OwnerWords('old $i', 'old $i'),
      ..._talk(40),
    ]);
    await tester.pump();
    await tester.pump();

    expect(tester.getTopLeft(find.text('words 39')), last);
  });

  testWidgets('a short chat has a line to read what is before', (tester) async {
    usePhone(tester);
    final host = ScriptedHost(_talk(1), older: More.there);
    await _open(tester, host);

    await tester.tap(find.text('이전 대화 보기'));

    expect(host.asked, ['loadOlder']);
  });

  testWidgets('a PC that is off offers nothing to read', (tester) async {
    usePhone(tester);
    await _open(tester, ScriptedHost(_talk(1), older: More.there, pcOn: false));

    expect(find.text('이전 대화 보기'), findsNothing);
  });

  testWidgets('a cut text has a press that reads the rest', (tester) async {
    usePhone(tester);
    final host = ScriptedHost(const [
      OwnerWords('w', 'long words…', rest: More.there),
    ]);
    await _open(tester, host);

    await tester.tap(find.text('더 보기'));

    expect(host.asked, ['loadRest w']);
  });

  Entry send(String id, {bool here = true, String chat = 'c'}) => Entry(
    id,
    kind: EntryKind.send,
    botId: 'b',
    chatId: chat,
    text: 'a send',
    at: demoNow,
    here: here,
  );

  HostHome holding(List<Entry> entries) => HostHome(
    pcs: [PcView('샘의 PC', at: demoNow, entries: entries)],
  );

  testWidgets('a waiting send leads to the screen that allows it', (
    tester,
  ) async {
    usePhone(tester);
    final led = <String>[];
    final host = ScriptedHost(const [
      SendLine('send a'),
    ], home: holding([send('mine'), send('other', chat: 'd')]));
    await _open(tester, host, led: led);

    await tester.tap(find.text('메시지를 보내도 될까요?'));

    expect(led, ['send mine']);

    // Which of two it is cannot be told, and Home lists both.
    host.showHome(holding([send('mine'), send('next')]));
    await tester.pump();
    await tester.tap(find.text('메시지를 보내도 될까요?'));

    // Nor is one that is not held yet.
    host.showHome(holding(const []));
    await tester.pump();
    await tester.tap(find.text('메시지를 보내도 될까요?'));

    expect(led, ['send mine', 'home', 'home']);
  });

  testWidgets('a send this phone cannot allow names the PC', (tester) async {
    usePhone(tester);
    final led = <String>[];
    const named = '\u2068샘의 PC\u2069에서 답해 주세요';
    for (final host in [
      ScriptedHost(const [
        SendLine('send a'),
      ], home: holding([send('mine', here: false)])),
      ScriptedHost(
        const [SendLine('send a')],
        pcOn: false,
        home: holding([send('mine')]),
      ),
    ]) {
      await _open(tester, host, led: led);

      await tester.tap(find.text(named));

      expect(find.byType(InkWell).hitTestable(), isNot(findsNothing));
      expect(
        find.descendant(
          of: find.byType(SendLineView),
          matching: find.byWidgetPredicate(
            (widget) =>
                widget is Line && widget.icon == LineIcon.chevronForward,
          ),
        ),
        findsNothing,
      );
    }
    expect(led, isEmpty);
  });

  testWidgets('the line of a waiting send stands as it is drawn', (
    tester,
  ) async {
    usePhone(tester);
    for (final here in [true, false]) {
      await _open(
        tester,
        ScriptedHost(const [
          WorkLine('w', work: 'w', state: WorkState.done, steps: 3),
          SendLine('send a'),
          OwnerWords('o', 'next'),
        ], home: holding([send('mine', here: here)])),
      );
      final work = tester.getRect(find.byType(WorkLineView));
      final line = tester.getRect(
        find.descendant(
          of: find.byType(SendLineView),
          matching: find.byType(InkWell),
        ),
      );
      final asked = tester.getRect(find.text('메시지를 보내도 될까요?'));
      final next = tester.getRect(find.byType(OwnerWordsView));

      expect(asked.left, 43);
      // The work's line reaches 6 under what is seen of it, and keeps
      // all of that over a line that is pressed, which is drawn where
      // it was all the same.
      expect(line.top - work.bottom, here ? 0 : 4);
      expect(line.height, here ? 44 : closeTo(46.8, 0.5));
      expect(next.top - line.bottom, here ? 10 : 16);
      if (here) expect(asked.center.dy - (work.bottom - 6), 22);
    }
  });

  testWidgets('words after a work stand as far from it as after a reply', (
    tester,
  ) async {
    usePhone(tester);
    await _open(
      tester,
      ScriptedHost(const [
        WorkLine('w', work: 'w', state: WorkState.done, steps: 3),
        OwnerWords('o', 'next'),
      ]),
    );

    // The line is centred in its 26, which end 16 above the words.
    final seen = tester.getRect(find.text('작업 3개')).center.dy + 13;
    expect(tester.getTopLeft(find.byType(OwnerWordsView)).dy - seen, 16);
  });
}
