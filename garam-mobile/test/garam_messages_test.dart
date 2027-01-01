import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/messages/garam_messages.dart';
import 'package:garam_mobile/messages/messages_port.dart';

import 'fake_api.dart';
import 'message_server.dart';

TypeMatcher<NotSent> _notSent(SendWhy why) =>
    isA<NotSent>().having((not) => not.why, 'why', why);

void main() {
  test('a garam of before has no messages', () async {
    expect(await GaramMessages(FakeApi().call).reachable(), isFalse);
    expect(await GaramMessages(MessageServer().call).reachable(), isTrue);
  });

  test('an answer that says nothing of the route tells nothing', () async {
    final api = FakeApi()
      ..answer('GET /v1/me/direct-message-recipients', {}, 503);
    expect(await GaramMessages(api.call).reachable(), isNull);
    expect(
      await GaramMessages((_, _, [_]) => throw const SocketException('off'))
          .reachable(),
      isNull,
    );
  });

  test('recipients are read with the own bot marked', () async {
    final server = MessageServer();
    final page = await GaramMessages(server.call).recipients('');
    expect(page.organizations, 1);
    expect([for (final one in page.recipients) one.mine], [false, true]);
    expect([for (final one in page.recipients) one.bot], [false, true]);
    await GaramMessages(server.call).recipients('박');
    expect(
      server.api
          .asksOf('GET /v1/me/direct-message-recipients')
          .last
          .queryParameters,
      {'q': '박'},
    );
  });

  test('a conversation there is not is told from one not read', () async {
    final messages = GaramMessages(FakeApi().call);
    await expectLater(
      messages.talk('seum', park),
      throwsA(isA<MessagesUnread>().having((u) => u.gone, 'gone', isTrue)),
    );
    final api = FakeApi()..answer('GET /v1/orgs/seum/direct-messages', {}, 503);
    await expectLater(
      GaramMessages(api.call).talk('seum', park),
      throwsA(isA<MessagesUnread>().having((u) => u.gone, 'gone', isFalse)),
    );
  });

  test('a refusal says why, and no answer says it may have gone', () async {
    final server = MessageServer();
    final messages = GaramMessages(server.call);
    Future<void> send() =>
        messages.send('seum', to: park, requestId: 'r', body: '글');
    for (final (status, reason, why) in [
      (409, 'message.recipient_unavailable', SendWhy.unavailable),
      (429, 'message.limit', SendWhy.limit),
      (409, 'message.request_reused', SendWhy.reused),
      (403, 'other', SendWhy.other),
    ]) {
      server.refusal = (status, reason);
      await expectLater(send(), throwsA(_notSent(why)));
    }
    server
      ..refusal = null
      ..loseAnswer = true;
    await expectLater(send(), throwsA(_notSent(SendWhy.unsure)));
  });

  test('no words of a message are logged or thrown', () async {
    final logs = keptLogs();
    final server = MessageServer()..refusal = (500, '');
    final messages = GaramMessages(server.call);
    Object? thrown;
    try {
      await messages.send('seum', to: park, requestId: 'r', body: '비밀 글');
    } on NotSent catch (not) {
      thrown = not;
    }
    server
      ..refusal = null
      ..loseAnswer = true;
    try {
      await messages.send('seum', to: park, requestId: 'r', body: '비밀 글');
    } on NotSent {
      // The log is what is looked at.
    }
    expect('$thrown ${logs.join()}', isNot(contains('비밀')));
    expect(logs.join(), isNot(contains('park')));
  });
}
