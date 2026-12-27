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
}) => SendValue(
  cardId: demoSend.id,
  digest: digest ?? demoSend.digest!,
  value: value,
  recipient: '이지민',
  recipientSpace: space,
  text: text,
  buttons: buttons,
  facts: const [Fact('첨부', '1개')],
);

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
    expect(find.text('첨부: 1개'), findsOneWidget);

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
