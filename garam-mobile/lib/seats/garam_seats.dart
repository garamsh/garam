/// The seats read from and answered to garam's API.
library;

import 'package:flutter/foundation.dart';

import '../api/garam_api.dart';
import 'seats_port.dart';

class GaramSeats implements SeatsPort {
  GaramSeats(this._call);

  final ApiCall _call;

  @override
  Future<SeatWaits> waiting(Map<String, String> orgs) async {
    final List<Map<String, Object?>> mine;
    try {
      mine = await _all(['me', 'bot-seats']);
    } on Exception catch (error) {
      debugPrint('own seats unread: ${error.runtimeType}');
      throw const SeatsUnread();
    }
    final applied = {
      for (final one in mine)
        if (one['state'] == 'applied') one['seat'],
    };
    final unread = <String, String>{};
    final others = await Future.wait([
      for (final MapEntry(key: org, value: name) in orgs.entries)
        _applications(org, name).catchError((Object error) {
          // One who may not read the seats of an organization has
          // none to answer there.
          if (error is! ApiRefused ||
              (error.status != 403 && error.status != 404)) {
            debugPrint('seats unread: ${error.runtimeType}');
            unread[org] = name;
          }
          return const <SeatWait>[];
        }),
    ]);
    return SeatWaits([
      for (final one in mine) ?_mine(one),
      for (final list in others)
        for (final wait in list)
          if (!applied.contains(wait.seat)) wait,
    ], unread: unread);
  }

  Future<List<Map<String, Object?>>> _all(List<String> path) async {
    final found = <Map<String, Object?>>[];
    String? token;
    do {
      final body = await ask(
        _call,
        'GET',
        apiPath(path, {'pageToken': ?token}),
      );
      found.addAll(objects(body['seats']));
      token = text(body['nextPageToken']);
    } while (token != null);
    return found;
  }

  Future<List<SeatWait>> _applications(String org, String name) async => [
    for (final seat in await _all(['orgs', org, 'seats']))
      ?_application(seat, org, name),
  ];

  static SeatWait? _application(
    Map<String, Object?> seat,
    String org,
    String orgName,
  ) {
    final id = text(seat['id']);
    final request = seat['request'];
    if (id == null ||
        seat['state'] != 'applied' ||
        request is! Map ||
        request['by'] != 'member') {
      return null;
    }
    final member = request['member'];
    return SeatWait(
      seat: id,
      org: org,
      orgName: orgName,
      stand: SeatStand.application,
      name: text(seat['name']) ?? '',
      at: time(request['at']) ?? DateTime(0),
      member: (member is Map ? text(member['name']) : null) ?? '',
    );
  }

  static SeatWait? _mine(Map<String, Object?> one) {
    final id = text(one['seat']);
    final org = one['organization'];
    final terms = one['terms'];
    if (id == null || org is! Map || terms is! Map) return null;
    final accepted = one['acceptedTerms'];
    final request = one['request'];
    final SeatStand stand;
    if (one['state'] == 'asked' &&
        request is Map &&
        request['by'] == 'organization') {
      stand = SeatStand.request;
    } else if (one['state'] == 'filled' &&
        accepted is Map &&
        _number(terms['version']) > _number(accepted['version']) &&
        one['declinedVersion'] != terms['version']) {
      stand = SeatStand.changed;
    } else {
      return null;
    }
    // A seat's address is grn:<slug>/iam/seat/<id>.
    final slug = id.substring(0, id.indexOf('/')).replaceFirst('grn:', '');
    return SeatWait(
      seat: id,
      org: slug,
      orgName: text(org['name']) ?? slug,
      stand: stand,
      name: text(terms['name']) ?? '',
      at:
          time(
            stand == SeatStand.request ? (request as Map)['at'] : terms['at'],
          ) ??
          DateTime(0),
    );
  }

  static int _number(Object? value) => value is int ? value : 0;

  static String _last(String seat) => seat.split('/').last;

  @override
  Future<SeatTerms?> read(SeatWait wait) async {
    try {
      return wait.stand == SeatStand.application
          ? await _readApplication(wait)
          : await _readMine(wait);
    } on ApiRefused catch (refused) {
      // Gone, or no longer the person's to read.
      if (refused.status == 403 || refused.status == 404) return null;
      throw const SeatsUnread();
    } on ApiUnanswered {
      throw const SeatsUnread();
    }
  }

  Future<SeatTerms?> _readApplication(SeatWait wait) async {
    final seat = await ask(
      _call,
      'GET',
      apiPath(['orgs', wait.org, 'seats', _last(wait.seat)]),
    );
    final now = _application(seat, wait.org, wait.orgName);
    if (now == null) return null;
    final request = seat['request']! as Map;
    return SeatTerms(
      wait: now,
      job: text(seat['job']) ?? '',
      instructions: text(seat['instructions']),
      version: _number(request['version']),
      request: text(request['id']) ?? '',
    );
  }

  Future<SeatTerms?> _readMine(SeatWait wait) async {
    for (final one in await _all(['me', 'bot-seats'])) {
      final now = _mine(one);
      if (now == null || now.seat != wait.seat) continue;
      final terms = one['terms']! as Map;
      final accepted = one['acceptedTerms'];
      final request = one['request'];
      return SeatTerms(
        wait: now,
        job: text(terms['job']) ?? '',
        instructions: text(terms['instructions']),
        accepted: now.stand == SeatStand.changed && accepted is Map
            ? text(accepted['instructions'])
            : null,
        version: _number(terms['version']),
        request: now.stand == SeatStand.request && request is Map
            ? text(request['id']) ?? ''
            : '',
      );
    }
    return null;
  }

  @override
  Future<List<SeatRight>?> rights(SeatTerms terms) async {
    final wait = terms.wait;
    try {
      if (await _older(terms)) return null;
      final body = await ask(
        _call,
        'GET',
        apiPath(['orgs', wait.org, 'seats', _last(wait.seat), 'rights']),
      );
      return [for (final right in objects(body['rights'])) ?_right(right)];
    } on Exception catch (error) {
      debugPrint('rights unread: ${error.runtimeType}');
      throw const SeatsUnread();
    }
  }

  static SeatRight? _right(Map<String, Object?> right) {
    final id = text(right['id']);
    if (id == null) return null;
    final kind = switch (right['kind']) {
      'app_connection' => SeatRightKind.appConnection,
      final String kind => SeatRightKind.values.asNameMap()[kind],
      _ => null,
    };
    return SeatRight(
      id: id,
      kind: kind,
      name: text(right['name']),
      role: text(right['role']),
      givable: right['givable'] == true && kind != SeatRightKind.policy,
    );
  }

  /// The registration an app from before the seats names for its seat
  /// (ADR-0393).
  static String _olderSlug(String seat) => 'reg-${_last(seat)}';

  /// Whether an older app made the application, which waits for its
  /// registration to be approved.
  Future<bool> _older(SeatTerms terms) async {
    try {
      final found = await ask(
        _call,
        'GET',
        apiPath([
          'orgs',
          terms.wait.org,
          'registered-bots',
          _olderSlug(terms.wait.seat),
        ]),
      );
      return found['state'] == 'requested' &&
          found['soulVersion'] == terms.version;
    } on ApiRefused catch (refused) {
      if (const {403, 404, 410}.contains(refused.status)) return false;
      rethrow;
    }
  }

  @override
  Future<void> approve(SeatTerms terms, List<String>? rights) {
    final wait = terms.wait;
    return rights == null
        ? _answer(
            [
              'orgs',
              wait.org,
              'registered-bots',
              _olderSlug(wait.seat),
              'approval',
            ],
            {'soulVersion': terms.version},
          )
        : _answer(
            ['orgs', wait.org, 'seat-applications', terms.request, 'approval'],
            {'version': terms.version, 'rights': rights},
          );
  }

  @override
  Future<void> decline(SeatTerms terms) {
    final wait = terms.wait;
    return _answer(
      [
        'orgs',
        wait.org,
        ...switch (wait.stand) {
          SeatStand.application => [
            'seat-applications',
            terms.request,
            'refusal',
          ],
          SeatStand.request => ['seat-requests', terms.request, 'refusal'],
          SeatStand.changed => ['seats', _last(wait.seat), 'terms', 'refusal'],
        },
      ],
      {'version': terms.version},
    );
  }

  Future<void> _answer(List<String> path, Map<String, Object?> body) async {
    try {
      await ask(_call, 'POST', apiPath(path), body);
    } on ApiRefused catch (refused) {
      throw SeatRefused(changed: refused.reason == 'bot_seat.changed');
    } on ApiUnanswered {
      throw const SeatRefused();
    }
  }
}
