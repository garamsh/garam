import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/design/screen_header.dart';
import 'package:garam_mobile/design/theme.dart';
import 'package:garam_mobile/home/send_screen.dart';
import 'package:garam_mobile/host/host_port.dart';

import '../demo/fake_host.dart';
import 'pumped_app.dart';
import 'scripted_host.dart';

Future<void> _pump(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
}

ScriptedHost _with(HostHome home) => ScriptedHost(const [], home: home);

HostHome _home(List<Entry> entries, {bool on = true}) => HostHome(
  pcs: [
    PcView(
      '샘의 PC',
      on: on,
      at: demoNow,
      bots: demoHome.pcs.single.bots,
      entries: entries,
      entriesTotal: entries.length,
    ),
  ],
);

SendValue _value({
  String value = 'v1',
  String? digest,
  String text = '내일 자료를 보냅니다.',
  Space space = const Organization('가람'),
  List<SendButton> buttons = const [
    SendButton.allowOnce,
    SendButton.rejectOnce,
  ],
  String recipient = '이지민',
  List<Fact> facts = const [Fact('due', '1월 3일')],
}) => SendValue(
  cardId: demoSend.id,
  digest: digest ?? demoSend.digest!,
  value: value,
  recipient: recipient,
  recipientSpace: space,
  text: text,
  buttons: buttons,
  facts: facts,
);

/// Whether the button named [label] takes a press.
bool _takes(WidgetTester tester, String label) =>
    tester
        .widget<InkWell>(
          find.ancestor(of: find.text(label), matching: find.byType(InkWell)),
        )
        .onTap !=
    null;

final _long = List.generate(40, (line) => '$line째 줄입니다.').join('\n');

Entry _card(EntryKind kind, {bool here = true}) => Entry(
  'c',
  kind: kind,
  botId: '진',
  at: demoNow,
  title: '해도 될까요?',
  text: '까닭입니다.',
  digest: 'd',
  here: here,
  buttons: const [CardButton('0', title: '하기')],
  facts: const [Fact('대상', '저장소')],
);

Future<ScriptedHost> _openSend(WidgetTester tester, Object sendValue) async {
  usePhone(tester);
  final host = _with(_home([demoSend]))..sendValue = sendValue;
  await pumpApp(tester, host: host);
  await tester.tap(find.text('메시지를 보내도 될까요?'));
  await _pump(tester);
  // The frame after the one that drew the whole finds where its end is.
  await tester.pump();
  return host;
}

void main() {
  testWidgets('the first button of a card is filled', (tester) async {
    usePhone(tester);
    await pumpApp(tester, host: _with(_home([demoQuestion])));
    final label = find.text('2분으로');
    var boundary = tester.renderObject(label);
    while (!boundary.isRepaintBoundary) {
      boundary = boundary.parent!;
    }
    // Inside the button and clear of its words.
    final at =
        Offset(tester.getTopLeft(label).dx - 20, tester.getCenter(label).dy) -
        (boundary as RenderBox).localToGlobal(Offset.zero);
    final colour = await tester.runAsync(() async {
      final image = await captureImage(tester.element(label));
      final bytes = (await image.toByteData())!;
      final start = (at.dy.round() * image.width + at.dx.round()) * 4;
      return [for (var i = 0; i < 3; i++) bytes.getUint8(start + i)];
    });

    final filled = paletteOf(tester.element(label)).primary;
    expect(colour, [
      for (final part in [filled.r, filled.g, filled.b]) (part * 255).round(),
    ]);
  });

  testWidgets('a button answers the card as it was shown', (tester) async {
    usePhone(tester);
    final host = _with(_home([demoQuestion]));
    await pumpApp(tester, host: host);

    await tester.tap(find.text('30초로'));
    await _pump(tester);

    expect(host.asked, ['answer ${demoQuestion.id} ${demoQuestion.digest} 1']);
  });

  for (final (name, entry) in [
    ('of a kind a phone cannot answer', _card(EntryKind.other)),
    ('whose text is cut', _card(EntryKind.choose, here: false)),
  ]) {
    testWidgets('a card $name offers no button', (tester) async {
      usePhone(tester);
      await pumpApp(tester, host: _with(_home([entry])));

      expect(find.text('하기'), findsNothing);
      expect(find.text('PC에서 답해 주세요'), findsOneWidget);
      expect(find.text('대상: 저장소'), findsOneWidget);
      await tester.pumpWidget(const SizedBox());

      await pumpApp(tester, host: _with(_home([_card(EntryKind.choose)])));
      expect(find.text('하기'), findsOneWidget);
    });
  }

  testWidgets('a card answered elsewhere says so', (tester) async {
    usePhone(tester);
    final entry = Entry(
      'c',
      kind: EntryKind.choose,
      botId: '진',
      at: demoNow,
      text: '해도 될까요?',
      digest: 'd',
      buttons: const [CardButton('0', title: '하기')],
      answered: const Answered('하기', device: '샘의 노트북'),
    );
    await pumpApp(tester, host: _with(_home([entry])));

    expect(find.text('샘의 노트북에서 답했습니다'), findsOneWidget);
  });

  testWidgets('an answer for a PC that is off can be taken back', (
    tester,
  ) async {
    usePhone(tester);
    final host = FakeHost(pcOn: false, home: demoOffHome);
    await pumpApp(tester, host: host);
    expect(find.text('PC가 켜지면 보냅니다'), findsOneWidget);
    expect(find.text('2분으로'), findsOneWidget);
    expect(find.text('30초로'), findsNothing);

    await tester.tap(find.text('되돌리기'));
    await _pump(tester);

    expect(find.text('30초로'), findsOneWidget);
  });

  testWidgets('a PC to be added again is named, with what to do', (
    tester,
  ) async {
    usePhone(tester);
    await pumpApp(tester, host: _with(const HostHome(lost: ['거실 PC'])));
    await tester.pumpAndSettle();

    expect(find.text('이 PC와 다시 연결해 주세요.'), findsOneWidget);
    expect(find.textContaining('PC에서 이 휴대폰을 뺀 뒤'), findsOneWidget);
    expect(find.text('거실 PC'), findsOneWidget);
    // What waits there is not known.
    expect(find.text('지금 기다리는 일이 없습니다'), findsNothing);
    // It is not said to be off.
    expect(find.textContaining('꺼져 있어'), findsNothing);
    expect(find.text('하는 일'), findsNothing);
  });

  testWidgets('the count is of everything that waits, and hidden while a '
      'source is missing', (tester) async {
    usePhone(tester);
    final host = _with(demoHome);
    await pumpApp(tester, host: host);
    Finder header(String said) => find.descendant(
      of: find.byType(ScreenHeader),
      matching: find.text(said),
    );
    expect(header('3'), findsOneWidget);

    host.showHome(HostHome(pcs: demoHome.pcs, missing: const ['garam']));
    await _pump(tester);

    expect(header('3'), findsNothing);
    expect(find.text('garam에서 가져오지 못했습니다'), findsOneWidget);
  });

  testWidgets('home says how many wait while another screen is shown', (
    tester,
  ) async {
    usePhone(tester);
    await pumpApp(tester, host: _with(demoHome));
    expect(find.bySemanticsLabel('홈, 3'), findsNothing);

    await tester.tap(find.text('채팅'));
    await _pump(tester);

    expect(find.bySemanticsLabel('홈, 3'), findsOneWidget);
  });

  testWidgets('with nothing waiting the screen says so', (tester) async {
    usePhone(tester);
    await pumpApp(tester, host: _with(const HostHome()));

    expect(find.text('답할 것이 없습니다.'), findsOneWidget);
  });

  testWidgets('a work counts its time while it is shown', (tester) async {
    usePhone(tester);
    var now = demoNow;
    await tester.pumpWidget(appOnHost(_with(demoHome), now: () => now));
    await _pump(tester);
    expect(find.text('48초'), findsOneWidget);

    now = now.add(const Duration(seconds: 5));
    await tester.pump(const Duration(seconds: 1));

    expect(find.text('53초'), findsOneWidget);
  });

  testWidgets('a message is read whole and then allowed', (tester) async {
    final host = await _openSend(tester, _value());
    expect(find.text('이지민'), findsOneWidget);
    expect(find.text('내일 자료를 보냅니다.'), findsOneWidget);
    expect(find.text('기한'), findsOneWidget);
    expect(find.text('1월 3일'), findsOneWidget);
    expect(find.text('아래에 더 있습니다'), findsNothing);

    await tester.tap(find.text('보내기'));
    await _pump(tester);
    expect(host.asked.last, 'answerSend v1 allowOnce');

    host.showHome(_home(const []));
    await _pump(tester);
    expect(find.byType(SendScreen), findsNothing);
  });

  testWidgets('only the answers the PC takes are offered', (tester) async {
    await _openSend(tester, _value(buttons: const [SendButton.rejectOnce]));

    expect(find.text('보내지 않기'), findsOneWidget);
    expect(find.text('보내기'), findsNothing);
  });

  testWidgets('a message the PC will not give is answered there', (
    tester,
  ) async {
    await _openSend(tester, const HostRefusal(Refusal.answerOnHost));

    expect(find.text('보내기'), findsNothing);
    expect(find.text('PC에서 답해 주세요'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());

    await _openSend(tester, _value());
    expect(find.text('보내기'), findsOneWidget);
  });

  testWidgets('a failed answer reads the message again', (tester) async {
    final host = await _openSend(tester, _value());
    host
      ..refusal = const HostRefusal(Refusal.unavailable)
      ..sendValue = _value(value: 'v2');

    await tester.tap(find.text('보내기'));
    await _pump(tester);
    expect(tester.takeException(), isA<HostRefusal>());
    const failed = '답하지 못했습니다. 다시 눌러 주세요.';
    expect(find.text(failed), findsOneWidget);

    host.refusal = null;
    await tester.tap(find.text('보내기'));
    await _pump(tester);
    expect(host.asked.last, 'answerSend v2 allowOnce');
    expect(find.text(failed), findsNothing);
  });

  testWidgets('the value is read again before it runs out', (tester) async {
    final host = await _openSend(tester, _value());
    host.sendValue = _value(value: 'v2');

    await tester.pump(const Duration(seconds: 100));
    await _pump(tester);
    await tester.tap(find.text('보내기'));
    await _pump(tester);

    expect(host.asked.last, 'answerSend v2 allowOnce');
  });

  testWidgets('a value of a card that changed meanwhile is not shown', (
    tester,
  ) async {
    final late = Completer<SendValue>();
    final host = await _openSend(tester, late.future);
    final changed = Entry(
      demoSend.id,
      kind: EntryKind.send,
      botId: demoSend.botId,
      at: demoSend.at,
      text: demoSend.text,
      digest: 'next',
    );
    host.sendValue = _value(digest: 'next', text: '고친 글입니다.');
    host.showHome(_home([changed]));
    await _pump(tester);

    late.complete(_value(text: '옛 글입니다.'));
    await _pump(tester);
    await _pump(tester);

    expect(find.text('옛 글입니다.'), findsNothing);
    expect(find.text('고친 글입니다.'), findsOneWidget);
  });

  testWidgets('where the message goes is shown', (tester) async {
    await _openSend(tester, _value());

    expect(find.text('가람'), findsWidgets);
  });

  testWidgets('a space the PC does not know is said to be so', (tester) async {
    await _openSend(tester, _value(space: const SpaceNotKnown()));

    expect(find.text('어느 공간인지 알 수 없습니다'), findsOneWidget);
    expect(find.text('개인'), findsNothing);
  });

  testWidgets('no value is read while the person answers one', (tester) async {
    final host = await _openSend(tester, _value());
    final answered = Completer<void>();
    host.answering = answered.future;
    await tester.tap(find.text('보내기'));
    await _pump(tester);

    await tester.pump(const Duration(seconds: 100));
    await _pump(tester);
    expect(host.asked.where((one) => one.startsWith('openSend')).length, 1);

    answered.complete();
    await _pump(tester);
    expect(host.asked.where((one) => one.startsWith('openSend')).length, 2);
  });

  testWidgets('nothing is decided once the PC goes off', (tester) async {
    final host = await _openSend(tester, _value());

    host.showHome(_home([demoSend], on: false));
    await _pump(tester);

    expect(find.text('보내기'), findsNothing);
    expect(find.text('내일 자료를 보냅니다.'), findsNothing);
    expect(find.text('PC가 켜지면 답할 수 있습니다'), findsOneWidget);
  });

  testWidgets('a long message is sent only once its end was seen', (
    tester,
  ) async {
    final host = await _openSend(tester, _value(text: _long));

    expect(find.text('아래에 더 있습니다'), findsOneWidget);
    expect(_takes(tester, '보내기'), isFalse);
    expect(_takes(tester, '보내지 않기'), isTrue);

    await tester.drag(
      find.byType(SingleChildScrollView),
      const Offset(0, -200),
    );
    await _pump(tester);
    expect(_takes(tester, '보내기'), isFalse);

    await tester.drag(
      find.byType(SingleChildScrollView),
      const Offset(0, -4000),
    );
    await _pump(tester);
    expect(find.text('아래에 더 있습니다'), findsNothing);
    expect(_takes(tester, '보내기'), isTrue);

    // Once seen it stays so.
    await tester.drag(
      find.byType(SingleChildScrollView),
      const Offset(0, 4000),
    );
    await _pump(tester);
    await tester.tap(find.text('보내기'));
    await _pump(tester);
    expect(host.asked.last, 'answerSend v1 allowOnce');
  });

  testWidgets('an answer that may have been done is not said to have failed', (
    tester,
  ) async {
    final host = await _openSend(tester, _value());
    host.refusal = const HostRefusal(Refusal.unknown);

    await tester.tap(find.text('보내기'));
    await _pump(tester);

    expect(tester.takeException(), isA<HostRefusal>());
    expect(find.text('보냈는지 알 수 없습니다. PC에서 확인해 주세요'), findsOneWidget);
    expect(find.text('답하지 못했습니다. 다시 눌러 주세요.'), findsNothing);
  });

  testWidgets('each fact is said in its own words', (tester) async {
    await _openSend(
      tester,
      _value(
        facts: const [
          Fact('title', '주간 보고'),
          Fact('move', 'assign'),
          Fact('due', '금요일\n받는 곳 모두'),
          Fact('parent', '정산'),
          Fact('question', '언제까지?'),
          Fact('button', '승인'),
          Fact('thread', '회의'),
          Fact('before', '앞 '),
          Fact('quote', '여기'),
          Fact('after', ' 뒤'),
          Fact('organization', '딴 조직'),
        ],
      ),
    );

    for (final words in [
      '주간 보고',
      '이 작업을 맡깁니다',
      '기한',
      '상위 작업',
      '질문',
      '단추',
      '글타래',
      '댓글을 다는 곳',
      '앞 여기 뒤',
    ]) {
      expect(find.text(words, findRichText: true), findsOneWidget);
    }
    // A line break stays within the value.
    expect(find.text('금요일\n받는 곳 모두', findRichText: true), findsOneWidget);
    expect(find.text('조직'), findsOneWidget);
    expect(find.text('딴 조직', findRichText: true), findsOneWidget);
    expect(find.text('보내기'), findsOneWidget);
  });

  testWidgets('every fact this app takes is drawn', (tester) async {
    for (final name in sendFacts) {
      // Two are said in words of the app's own.
      final (value, drawn) = switch (name) {
        'move' => ('assign', '이 작업을 맡깁니다'),
        'unshown' => ('thread', '일부는 보여 드리지 못합니다'),
        _ => ('값 $name', '값 $name'),
      };
      await _openSend(tester, _value(facts: [Fact(name, value)]));

      expect(
        find.textContaining(drawn, findRichText: true),
        findsOneWidget,
        reason: name,
      );
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('choices offered twice do not stop a send', (tester) async {
    await _openSend(
      tester,
      _value(facts: const [Fact('button', '승인'), Fact('button', '거절')]),
    );

    expect(find.text('보내기'), findsOneWidget);
  });

  testWidgets('a fact this app cannot say leaves the send to the PC', (
    tester,
  ) async {
    for (final facts in const [
      [Fact('첨부', '1개')],
      [Fact('move', 'sell')],
      // Only one of the two would be drawn.
      [Fact('title', '주간 보고'), Fact('title', '다른 것')],
      [Fact('unshown', 'thread'), Fact('unshown', 'quote')],
    ]) {
      await _openSend(tester, _value(facts: facts));

      expect(find.text('PC에서 보고 보내 주세요'), findsOneWidget);
      expect(find.text('보내기'), findsNothing);
      expect(find.text('보내지 않기'), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('a recipient with no name is said to be unknown', (tester) async {
    for (final name in ['', '  ', '\u200B']) {
      await _openSend(tester, _value(recipient: name));

      expect(tester.takeException(), isNull);
      expect(find.text('받는 사람을 알 수 없습니다'), findsOneWidget);
      expect(find.text('보내기'), findsNothing);
      await tester.pumpWidget(const SizedBox());
    }
  });

  testWidgets('invisible characters are drawn where they are', (tester) async {
    for (final value in [
      _value(recipient: '이지\u200B민'),
      _value(recipient: '이지\n민'),
      _value(text: '내일 \u202E보냅니다.'),
      _value(space: const Organization('가\u{E0061}람')),
      _value(facts: const [Fact('due', '1월\u2060')]),
    ]) {
      await _openSend(tester, value);

      expect(find.text('보이지 않는 글자가 있습니다'), findsOneWidget);
      expect(find.textContaining('[U+', findRichText: true), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
    }

    await _openSend(tester, _value(text: '좋아요 ❤️ 👨‍👩‍👧\n끝'));
    expect(find.text('보이지 않는 글자가 있습니다'), findsNothing);
  });

  testWidgets('what arrives while a send is answered waits for the answer', (
    tester,
  ) async {
    final host = await _openSend(tester, _value());
    final answered = Completer<void>();
    host.answering = answered.future;
    await tester.tap(find.text('보내기'));
    await _pump(tester);
    expect(host.stands!(), isTrue);

    final changed = Entry(
      demoSend.id,
      kind: EntryKind.send,
      botId: demoSend.botId,
      at: demoSend.at,
      text: demoSend.text,
      digest: 'next',
    );
    host.sendValue = _value(value: 'v2', digest: 'next', text: '고친 글입니다.');
    host.showHome(_home([changed]));
    await _pump(tester);

    expect(find.text('내일 자료를 보냅니다.', findRichText: true), findsOneWidget);
    expect(host.stands!(), isFalse);
    await tester.tap(find.text('보내기'), warnIfMissed: false);
    await _pump(tester);
    expect(host.asked.where((one) => one.startsWith('answerSend')).length, 1);

    answered.complete();
    await _pump(tester);
    await _pump(tester);
    expect(find.text('고친 글입니다.', findRichText: true), findsOneWidget);
  });

  testWidgets('a send no longer stands once the PC or the screen is gone', (
    tester,
  ) async {
    final host = await _openSend(tester, _value());
    host.answering = Completer<void>().future;
    await tester.tap(find.text('보내기'));
    await _pump(tester);

    host.showHome(_home([demoSend], on: false));
    await _pump(tester);
    expect(host.stands!(), isFalse);

    host.showHome(_home([demoSend]));
    await _pump(tester);
    expect(host.stands!(), isTrue);
    // The buttons drawn anew take no second answer while one is out.
    await tester.tap(find.text('보내기'));
    await _pump(tester);
    expect(host.asked.where((one) => one.startsWith('answerSend')).length, 1);

    Navigator.of(tester.element(find.byType(SendScreen))).pop();
    await tester.pump();
    expect(host.stands!(), isFalse);
    await _pump(tester);
    expect(host.stands!(), isFalse);
  });

  testWidgets('at the largest text nothing overflows', (tester) async {
    usePhone(tester, size: const Size(320, 640), textScale: 3.2);
    for (final home in [demoHome, demoOffHome]) {
      await pumpApp(tester, host: FakeHost(home: home, pcOn: false));
      await tester.drag(find.byType(ListView), const Offset(0, -2000));
      await _pump(tester);
      await tester.pumpWidget(const SizedBox());
    }
  });
}
