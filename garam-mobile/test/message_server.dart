import 'dart:async';
import 'dart:io';

import 'fake_api.dart';

const park = 'grn:root/iam/user/park';
const me = 'grn:root/iam/user/sam';
const roa = 'grn:seum/iam/seat/roa';

/// garam's direct messages as the contract answers them, for one
/// conversation with [park].
class MessageServer {
  MessageServer() {
    api
      ..answer('GET /v1/me', {'grn': me, 'nickname': '샘'})
      ..answer('GET /v1/me/bot-seats', {
        'seats': [
          {'seat': roa},
        ],
      });
    api.on['GET /v1/me/direct-message-recipients'] = (uri, _) {
      final query = uri.queryParameters['q'] ?? '';
      return (
        200,
        {
          'recipients': [
            for (final one in recipients)
              if ('${one['name']}'.contains(query)) one,
          ],
          'orgs': [
            {'org': 'seum', 'name': '세움', 'state': 'read'},
          ],
        },
      );
    };
    api.on['GET /v1/orgs/seum/direct-messages'] = (uri, _) {
      final token = int.tryParse(uri.queryParameters['pageToken'] ?? '');
      final end = token ?? kept.length;
      final start = end > page ? end - page : 0;
      return (
        200,
        {
          'messages': kept.sublist(start, end),
          'with': other,
          'canSend': canSend,
          if (start > 0) 'nextPageToken': '$start',
        },
      );
    };
    api.on['POST /v1/orgs/seum/direct-messages'] = (_, body) {
      final draft = body! as Map<String, Object?>;
      if (refusal case final refusal?) {
        return (refusal.$1, {'reason': refusal.$2});
      }
      final id = draft['requestId']! as String;
      final before = _sent[id];
      if (before != null) {
        if (before['body'] != draft['body']) {
          return (409, {'reason': 'message.request_reused'});
        }
        return (201, before);
      }
      final message = say(me, draft['to']! as String, '${draft['body']}');
      _sent[id] = message;
      return (201, message);
    };
  }

  final api = FakeApi();

  /// The messages kept, the oldest first, and how many a page holds.
  final kept = <Map<String, Object?>>[];
  var page = 50;
  var canSend = true;
  Map<String, Object?> other = {
    'id': park,
    'kind': 'person',
    'name': '박서연',
    'deleted': false,
  };
  List<Map<String, Object?>> recipients = [
    {
      'org': 'seum',
      'orgName': '세움',
      'id': park,
      'kind': 'person',
      'name': '박서연',
    },
    {'org': 'seum', 'orgName': '세움', 'id': roa, 'kind': 'bot', 'name': '로아'},
  ];
  final _sent = <String, Map<String, Object?>>{};

  /// A refusal every send answers with.
  (int, String)? refusal;

  /// The next answer to a send is lost, after it was kept.
  var loseAnswer = false;

  /// Holds every send until it completes.
  Completer<void>? hold;

  Map<String, Object?> say(String from, String to, String body) {
    final message = {
      'id': 'm${kept.length}',
      'from': from,
      'to': to,
      'body': body,
      'createdAt': DateTime.utc(2027, 1, 1, 0, kept.length).toIso8601String(),
    };
    kept.add(message);
    return message;
  }

  Future<(int, Map<String, Object?>)> call(
    String method,
    String path, [
    Object? body,
  ]) async {
    final sends = method == 'POST' && path.endsWith('/direct-messages');
    if (sends) await hold?.future;
    final answer = await api.call(method, path, body);
    if (sends && loseAnswer) {
      loseAnswer = false;
      throw const SocketException('lost');
    }
    return answer;
  }

  /// The drafts sent, in order.
  List<Map<String, Object?>> get sends => [
    for (final (method, path, body) in api.asked)
      if (method == 'POST' && path.path.endsWith('/direct-messages'))
        body! as Map<String, Object?>,
  ];
}
