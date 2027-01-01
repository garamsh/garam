/// Messages read from and sent to garam's API.
library;

import 'package:flutter/foundation.dart';

import '../api/garam_api.dart';
import 'messages_port.dart';

class GaramMessages implements MessagesPort {
  GaramMessages(this._call);

  final ApiCall _call;

  static const _recipients = ['me', 'direct-message-recipients'];

  @override
  Future<bool?> reachable() async {
    try {
      await ask(_call, 'GET', apiPath(_recipients, {'pageSize': '1'}));
      return true;
    } on ApiRefused catch (refused) {
      // A garam of before does not have the route.
      return refused.status == 404 ? false : null;
    } on ApiUnanswered {
      return null;
    }
  }

  @override
  Future<RecipientPage> recipients(String query, {String? pageToken}) async {
    final mine = _mySeats();
    final body = await _read(
      apiPath(_recipients, {
        if (query.isNotEmpty) 'q': query,
        'pageToken': ?pageToken,
      }),
    );
    final own = await mine;
    return RecipientPage(
      recipients: [
        for (final one in objects(body['recipients'])) ?_recipient(one, own),
      ],
      organizations: objects(body['orgs']).length,
      gaps: gapsOf(body['orgs']),
      next: text(body['nextPageToken']),
    );
  }

  /// The seats that are the person's own bots. The list of recipients
  /// does not say which; one not read leaves the bot unmarked.
  Future<Set<String>> _mySeats() async {
    final seats = <String>{};
    try {
      String? token;
      do {
        final body = await ask(
          _call,
          'GET',
          apiPath(['me', 'bot-seats'], {'pageToken': ?token}),
        );
        seats.addAll([
          for (final one in objects(body['seats'])) ?text(one['seat']),
        ]);
        token = text(body['nextPageToken']);
      } while (token != null);
    } on Exception catch (error) {
      debugPrint('own bots unread: ${error.runtimeType}');
    }
    return seats;
  }

  static Recipient? _recipient(Map<String, Object?> one, Set<String> own) {
    final org = text(one['org']);
    final id = text(one['id']);
    if (org == null || id == null) return null;
    return Recipient(
      org: org,
      orgName: text(one['orgName']) ?? org,
      id: id,
      bot: one['kind'] == 'bot',
      name: text(one['name']) ?? '',
      look: lookOf(one['look']),
      teams: [for (final team in objects(one['teams'])) ?text(team['name'])],
      mine: own.contains(id),
    );
  }

  Future<Map<String, Object?>> _read(Uri path) async {
    try {
      return await ask(_call, 'GET', path);
    } on ApiRefused catch (refused) {
      throw MessagesUnread(gone: refused.status == 404);
    } on ApiUnanswered {
      throw const MessagesUnread();
    }
  }

  @override
  Future<Talk> talk(String org, String other, {String? older}) async {
    final body = await _read(
      apiPath(
        ['orgs', org, 'direct-messages'],
        {'with': other, 'pageToken': ?older},
      ),
    );
    final who = body['with'];
    if (who is! Map<String, Object?>) throw const MessagesUnread();
    return Talk(
      messages: [for (final one in objects(body['messages'])) ?_message(one)],
      other: Counterpart(
        id: text(who['id']) ?? other,
        bot: who['kind'] == 'bot',
        name: text(who['name']) ?? '',
        look: lookOf(who['look']),
        deleted: who['deleted'] == true,
      ),
      canSend: body['canSend'] == true,
      older: text(body['nextPageToken']),
    );
  }

  static DirectMessage? _message(Map<String, Object?> one) {
    final id = text(one['id']);
    final from = text(one['from']);
    final at = time(one['createdAt']);
    final body = one['body'];
    if (id == null || from == null || at == null || body is! String) {
      return null;
    }
    return DirectMessage(id: id, from: from, body: body, at: at);
  }

  @override
  Future<DirectMessage> send(
    String org, {
    required String to,
    required String requestId,
    required String body,
  }) async {
    final Map<String, Object?> answer;
    try {
      answer = await ask(
        _call,
        'POST',
        apiPath(['orgs', org, 'direct-messages']),
        {'requestId': requestId, 'to': to, 'body': body},
      );
    } on ApiRefused catch (refused) {
      throw NotSent(switch (refused.reason) {
        'message.recipient_unavailable' => SendWhy.unavailable,
        'message.limit' => SendWhy.limit,
        'message.request_reused' => SendWhy.reused,
        _ => SendWhy.other,
      });
    } on ApiUnanswered {
      throw const NotSent(SendWhy.unsure);
    }
    // One that cannot be read may still have been kept.
    return _message(answer) ?? (throw const NotSent(SendWhy.unsure));
  }

  @override
  Future<String?> myName() async {
    try {
      return text((await ask(_call, 'GET', apiPath(['me'])))['nickname']);
    } on Exception catch (error) {
      debugPrint('own name unread: ${error.runtimeType}');
      return null;
    }
  }
}
