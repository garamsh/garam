import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/auth/lock_gate.dart';
import 'package:garam_mobile/design/measures.dart';
import 'package:garam_mobile/inbox/garam_inbox.dart';
import 'package:garam_mobile/messages/draft.dart';
import 'package:garam_mobile/messages/garam_messages.dart';
import 'package:garam_mobile/messages/recipient_sheet.dart';
import 'package:garam_mobile/messages/talk_screen.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import 'message_server.dart';
import 'pumped_app.dart';

final _now = DateTime.utc(2027, 1, 1, 5).toLocal();

Future<void> _settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 500));
  await tester.pump(const Duration(milliseconds: 500));
}

Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.tap(finder);
  await _settle(tester);
}

Future<void> _app(
  WidgetTester tester,
  MessageServer server, {
  double textScale = 1,
}) async {
  usePhone(tester, textScale: textScale);
  await tester.pumpWidget(
    GaramApp(
      host: FakeHost(),
      lock: FakeLock(on: false),
      session: FakeSession(),
      cowork: FakeCowork(),
      inbox: GaramInbox(server.call),
      messages: GaramMessages(server.call),
      locale: const Locale('ko'),
      now: () => _now,
    ),
  );
  await _settle(tester);
}

Finder get _write => find.byTooltip('새 메시지');
Finder get _words => find.widgetWithText(TextField, '메시지');

bool _canSend(WidgetTester tester) =>
    tester.widget<FilledButton>(find.byType(FilledButton)).enabled;

Future<void> _writeTo(WidgetTester tester, String name, String words) async {
  await _tap(tester, _write);
  await _tap(tester, find.text('받는 이'));
  await _tap(tester, find.text(name));
  await tester.enterText(_words, words);
  await _settle(tester);
}

/// A row of the Inbox for the conversation with [park].
void _row(
  MessageServer server, {
  Map<String, Object?> from = const {'id': park, 'name': '박서연'},
}) => server.api.answer('GET /v1/me/inbox', {
  'rows': [
    {
      'id': 'r1',
      'org': 'seum',
      'orgName': '세움',
      'at': _now.toUtc().toIso8601String(),
      'kind': 'mail',
      'link': 'grn:seum/iam/direct-message/user/park#message=m0',
      'of': {'type': 'mail', 'id': 'm0'},
      'turn': 'none',
      'preview': 'read',
      'title': '점검은 제가 갑니다',
      'from': from,
      'read': false,
    },
  ],
  'yours': 0,
  'unread': 1,
  'orgs': <Object?>[],
});

Future<void> _open(WidgetTester tester, MessageServer server) async {
  _row(server);
  await _app(tester, server);
  await _tap(tester, find.text('점검은 제가 갑니다'));
}

Future<void> _reply(WidgetTester tester, String words) async {
  await _tap(tester, find.text('박서연에게 답장'));
  await tester.enterText(find.byType(TextField), words);
  await _settle(tester);
}

void main() {
  testWidgets('a garam of before shows no way to write', (tester) async {
    final server = MessageServer();
    server.api.on.remove('GET /v1/me/direct-message-recipients');
    await _app(tester, server);
    expect(find.text('내 차례'), findsOneWidget);
    expect(_write, findsNothing);
  });

  testWidgets('a message goes to the one chosen, and is shown', (tester) async {
    final server = MessageServer();
    await _app(tester, server);
    await _tap(tester, _write);
    expect(_canSend(tester), isFalse);
    await tester.enterText(_words, '진열대는 수요일에 옵니다.');
    await tester.pump();
    expect(_canSend(tester), isFalse, reason: 'to no one yet');
    await _tap(tester, find.text('받는 이'));
    expect(find.text('내 봇'), findsOneWidget);
    await _tap(tester, find.text('박서연'));
    await _tap(tester, find.text('보내기'));

    expect(server.sends.single['to'], park);
    expect(server.sends.single['body'], '진열대는 수요일에 옵니다.');
    expect(find.byType(TalkScreen), findsOneWidget);
    expect(find.text('진열대는 수요일에 옵니다.'), findsOneWidget);
    expect(find.text('샘'), findsWidgets);
  });

  testWidgets('what is written is there again after closing', (tester) async {
    await _app(tester, MessageServer());
    await _writeTo(tester, '박서연', '아직 쓰는 중');
    await _tap(tester, find.byTooltip('닫기'));
    await _tap(tester, _write);
    expect(find.text('아직 쓰는 중'), findsOneWidget);
    expect(find.text('박서연'), findsOneWidget);
  });

  testWidgets('a second press sends nothing more', (tester) async {
    final server = MessageServer()..hold = Completer<void>();
    await _app(tester, server);
    await _writeTo(tester, '박서연', '한 통');
    final press = tester.widget<FilledButton>(find.byType(FilledButton));
    press.onPressed!();
    press.onPressed!();
    await tester.pump();
    expect(_canSend(tester), isFalse);
    server.hold!.complete();
    await _settle(tester);
    expect(server.sends, hasLength(1));
  });

  testWidgets('sending again after no answer sends one message', (
    tester,
  ) async {
    final server = MessageServer()..loseAnswer = true;
    await _app(tester, server);
    await _writeTo(tester, '박서연', '한 통');
    await _tap(tester, find.text('보내기'));
    expect(find.text('보내졌는지 확인하지 못했습니다. 다시 보내도 한 통만 갑니다.'), findsOneWidget);
    expect(find.text('한 통'), findsOneWidget, reason: 'the words stay');
    await _tap(tester, find.text('보내기'));

    final ids = [for (final one in server.sends) one['requestId']];
    expect(ids, hasLength(2));
    expect(ids.toSet(), hasLength(1));
    expect(server.kept, hasLength(1));
  });

  testWidgets('one closed while it is on its way opens nothing', (
    tester,
  ) async {
    final server = MessageServer()..hold = Completer<void>();
    await _app(tester, server);
    await _writeTo(tester, '박서연', '한 통');
    await tester.tap(find.text('보내기'));
    await tester.pump();
    await tester.tap(find.byTooltip('닫기'));
    await tester.pump(const Duration(milliseconds: 50));
    server.hold!.complete();
    await _settle(tester);
    expect(find.byType(TalkScreen), findsNothing);
    expect(find.text('내 차례'), findsOneWidget);
  });

  testWidgets('other words after no answer are another message', (
    tester,
  ) async {
    final server = MessageServer()..loseAnswer = true;
    await _app(tester, server);
    await _writeTo(tester, '박서연', '처음');
    await _tap(tester, find.text('보내기'));
    await tester.enterText(_words, '고친 글');
    await _settle(tester);
    await _tap(tester, find.text('보내기'));
    expect({for (final one in server.sends) one['requestId']}, hasLength(2));
    expect(server.kept, hasLength(2));
  });

  testWidgets('each refusal is said, with the words kept', (tester) async {
    final server = MessageServer();
    await _app(tester, server);
    await _writeTo(tester, '박서연', '글');
    for (final (status, reason, said) in [
      (409, 'message.recipient_unavailable', '지금은 이 상대에게 보낼 수 없습니다.'),
      (429, 'message.limit', '한 시간에 보낼 수 있는 수를 넘었습니다. 잠시 뒤에 다시 보내 주세요.'),
      (403, 'other', '보내지 못했습니다. 다시 시도해 주세요.'),
    ]) {
      server.refusal = (status, reason);
      await _tap(tester, find.text('보내기'));
      expect(find.text(said), findsOneWidget);
      expect(find.text('글'), findsOneWidget);
    }
  });

  testWidgets('words past the longest are not sent', (tester) async {
    final server = MessageServer();
    await _app(tester, server);
    await _writeTo(tester, '박서연', '가' * 10923);
    await _tap(tester, find.text('보내기'));
    expect(find.text('글이 너무 깁니다. 나눠서 보내 주세요.'), findsOneWidget);
    expect(server.sends, isEmpty);
  });

  for (final (scale, under) in [(1.0, false), (2.0, true)]) {
    testWidgets('a recipient\'s organization at text $scale', (tester) async {
      final server = MessageServer()
        ..recipients = [
          {'org': 'seum', 'orgName': '세움', 'id': park, 'name': '박서연'},
          {
            'org': 'seum',
            'orgName': '세움',
            'id': roa,
            'kind': 'bot',
            'name': '로아',
          },
        ];
      server.recipients.first['kind'] = 'person';
      await _app(tester, server, textScale: scale);
      await _tap(tester, _write);
      await _tap(tester, find.text('받는 이'));
      final name = tester.getRect(find.text('박서연'));
      final row = tester.getRect(
        find.ancestor(of: find.text('박서연'), matching: find.byType(InkWell)),
      );
      final place = tester.getRect(
        find.ancestor(
          of: find.text('세움'),
          matching: find.byType(RecipientPlace),
        ),
      );
      if (under) {
        expect(place.top, greaterThanOrEqualTo(name.bottom));
        expect(place.left, name.left);
      } else {
        expect(place.right, row.right - NewTaskMeasures.optionSide);
        expect(place.center.dy, closeTo(name.center.dy, 2));
      }
    });
  }

  testWidgets('a list of recipients that did not come says so', (tester) async {
    final server = MessageServer();
    final answers = server.api.on['GET /v1/me/direct-message-recipients']!;
    await _app(tester, server);
    server.api.on['GET /v1/me/direct-message-recipients'] = (_, _) => (500, {});
    await _tap(tester, _write);
    await _tap(tester, find.text('받는 이'));
    expect(find.text('받는 이 목록을 읽지 못했습니다.'), findsOneWidget);
    server.api.on['GET /v1/me/direct-message-recipients'] = answers;
    await _tap(tester, find.text('다시 시도'));
    expect(find.text('박서연'), findsOneWidget);
  });

  testWidgets('a search asks the server, and may find no one', (tester) async {
    final server = MessageServer();
    await _app(tester, server);
    await _tap(tester, _write);
    await _tap(tester, find.text('받는 이'));
    await tester.enterText(find.widgetWithText(TextField, '찾기'), '없는');
    await _settle(tester);
    expect(find.text('찾는 이름이 없습니다'), findsOneWidget);
    await tester.enterText(find.widgetWithText(TextField, '찾기'), '로');
    await _settle(tester);
    expect(find.text('로아'), findsOneWidget);
    expect(find.text('박서연'), findsNothing);
  });

  testWidgets('a line of the Inbox opens its conversation', (tester) async {
    final server = MessageServer()
      ..say(me, park, '누가 가나요?')
      ..say(park, me, '점검은 제가 갑니다.');
    await _open(tester, server);
    expect(find.text('누가 가나요?'), findsOneWidget);
    expect(find.text('점검은 제가 갑니다.'), findsOneWidget);
    expect(
      server.api
          .asksOf('GET /v1/orgs/seum/direct-messages')
          .single
          .queryParameters['with'],
      park,
    );
    expect(
      tester.getTopLeft(find.text('누가 가나요?')).dy,
      lessThan(tester.getTopLeft(find.text('점검은 제가 갑니다.')).dy),
    );
  });

  testWidgets('a reply is sent from where it is read', (tester) async {
    final server = MessageServer()..say(park, me, '점검은 제가 갑니다.');
    await _open(tester, server);
    await _reply(tester, '고맙습니다.');
    await _tap(tester, find.byTooltip('보내기'));
    expect(server.sends.single['to'], park);
    expect(find.text('고맙습니다.'), findsOneWidget);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      isEmpty,
    );
  });

  testWidgets('a reply left unsure is sent once after coming back', (
    tester,
  ) async {
    final server = MessageServer()
      ..say(park, me, '점검은 제가 갑니다.')
      ..loseAnswer = true;
    await _open(tester, server);
    await _reply(tester, '고맙습니다.');
    await _tap(tester, find.byTooltip('보내기'));
    await _tap(tester, find.bySemanticsLabel('뒤로'));
    await _tap(tester, find.text('점검은 제가 갑니다'));
    await _tap(tester, find.byTooltip('보내기'));
    expect({for (final one in server.sends) one['requestId']}, hasLength(1));
    expect(server.kept, hasLength(2));
  });

  testWidgets('one whose account is gone cannot be answered', (tester) async {
    final server = MessageServer()
      ..say(park, me, '점검은 제가 갑니다.')
      ..canSend = false
      ..other = {'id': park, 'kind': 'person', 'deleted': true};
    await _open(tester, server);
    expect(find.text('나간 사람'), findsWidgets);
    expect(find.text('더는 답장할 수 없는 사람입니다'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
    expect(find.textContaining('에게 답장'), findsNothing);
  });

  testWidgets('a kept reply offers no box where none can be sent', (
    tester,
  ) async {
    final server = MessageServer()..say(park, me, '점검은 제가 갑니다.');
    await _open(tester, server);
    await _reply(tester, '쓰던 글');
    await _tap(tester, find.bySemanticsLabel('뒤로'));
    server.canSend = false;
    await _tap(tester, find.text('점검은 제가 갑니다'));
    expect(find.byType(TextField), findsNothing);
    expect(find.text('더는 답장할 수 없는 사람입니다'), findsOneWidget);
  });

  testWidgets('a bot that cannot be answered is not called a person', (
    tester,
  ) async {
    final server = MessageServer()
      ..say(park, me, '점검은 제가 갑니다.')
      ..canSend = false
      ..other = {'id': park, 'kind': 'bot', 'name': '로아', 'deleted': false};
    await _open(tester, server);
    expect(find.text('지금은 이 봇에게 답장할 수 없습니다'), findsOneWidget);
    expect(find.text('더는 답장할 수 없는 사람입니다'), findsNothing);
  });

  testWidgets('the reply box takes half of what is above the keyboard', (
    tester,
  ) async {
    final server = MessageServer()..say(park, me, '점검은 제가 갑니다.');
    await _open(tester, server);
    tester.platformDispatcher.textScaleFactorTestValue = 3;
    tester.view.viewInsets = const FakeViewPadding(bottom: 600);
    await _reply(tester, '긴 글\n' * 20);
    final head = tester.getRect(find.bySemanticsLabel('뒤로'));
    final box = tester.getRect(
      find
          .ancestor(
            of: find.byType(TextField),
            matching: find.byType(Container),
          )
          .first,
    );
    expect(box.height, lessThanOrEqualTo((844 - 300 - head.bottom) / 2));
    expect(tester.takeException(), isNull);
  });

  for (final (deleted, name, shown) in [
    (true, '', '나간 사람'),
    (false, '', ''),
    (false, '박서연', '박서연'),
  ]) {
    testWidgets('an Inbox sender, deleted $deleted, named "$name"', (
      tester,
    ) async {
      final server = MessageServer();
      _row(server, from: {'id': park, 'name': name, 'deleted': deleted});
      await _app(tester, server);
      expect(
        find.text('나간 사람'),
        shown == '나간 사람' ? findsOneWidget : findsNothing,
      );
      if (shown.isNotEmpty) expect(find.text(shown), findsOneWidget);
    });
  }

  testWidgets('older messages are read as the top is neared', (tester) async {
    final server = MessageServer()..page = 20;
    for (var i = 0; i < 45; i++) {
      server.say(park, me, '글 $i');
    }
    await _open(tester, server);
    expect(find.text('글 44'), findsOneWidget);
    for (var i = 0; i < 8; i++) {
      await tester.drag(find.byType(ListView).last, const Offset(0, 900));
      await _settle(tester);
    }
    expect(find.text('글 0'), findsOneWidget);
  });

  testWidgets('a conversation that is not there says so', (tester) async {
    final server = MessageServer();
    server.api.on.remove('GET /v1/orgs/seum/direct-messages');
    await _open(tester, server);
    expect(find.text('열 수 없는 메시지입니다.'), findsOneWidget);
  });

  testWidgets('nothing read stays behind the lock', (tester) async {
    usePhone(tester);
    final server = MessageServer()..say(park, me, '점검은 제가 갑니다.');
    final draft = MessageDraft();
    addTearDown(draft.dispose);
    Widget screen({required bool shut}) => appOn(
      LockShut(
        shut: shut,
        child: TalkScreen(
          messages: GaramMessages(server.call),
          org: 'seum',
          orgName: '세움',
          other: park,
          draft: draft,
          now: () => _now,
        ),
      ),
    );
    await tester.pumpWidget(screen(shut: false));
    await _settle(tester);
    expect(find.text('점검은 제가 갑니다.'), findsOneWidget);
    await tester.pumpWidget(screen(shut: true));
    await tester.pump();
    expect(find.text('점검은 제가 갑니다.'), findsNothing);
    await tester.pumpWidget(screen(shut: false));
    await _settle(tester);
    expect(find.text('점검은 제가 갑니다.'), findsOneWidget);
  });
}
