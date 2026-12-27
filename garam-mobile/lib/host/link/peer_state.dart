/// What the phone keeps of each PC it exchanges envelopes with
/// (specs/remote-devices §9): the numbers it takes and gives, the words
/// that PC does not have yet, and what it confirmed of the list. All of
/// one PC is written at once, so that a number and what came with it are
/// stored together.
library;

import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:garam_remote/garam_remote.dart';

/// A kept word that the PC has not said it has.
final class Waiting {
  const Waiting({
    required this.number,
    required this.id,
    required this.name,
    this.data,
    this.until = 0,
  });

  Waiting.read(Json json)
    : number = json['number']! as int,
      id = RandomId.read(json['id']),
      name = json['name']! as String,
      data = json['data'] as Json?,
      until = json['until']! as int;

  final int number;
  final RandomId id;
  final String name;
  final Json? data;

  /// When it ends, 0 until it is first sealed.
  final int until;

  Waiting endingAt(int until) =>
      Waiting(number: number, id: id, name: name, data: data, until: until);

  Json get json => {
    'number': number,
    'id': id.text,
    'name': name,
    'data': data,
    'until': until,
  };
}

final class PeerState {
  const PeerState({
    this.marks = const Marks(),
    this.rows = const [],
    this.next = const {},
    this.lastAt = 0,
    this.waiting = const [],
    this.confirmed = const [],
    this.keyDocument,
  });

  PeerState.read(Json json)
    : marks = Marks.read(json['marks']! as Json),
      rows = [
        for (final row in json['rows']! as List<Object?>)
          Row.read(row! as Json),
      ],
      next = {
        for (final MapEntry(:key, :value) in (json['next']! as Json).entries)
          EnvelopeClass.values.byName(key): value! as int,
      },
      lastAt = json['lastAt']! as int,
      waiting = [
        for (final one in json['waiting']! as List<Object?>)
          Waiting.read(one! as Json),
      ],
      confirmed = [
        for (final entry in json['confirmed']! as List<Object?>)
          Hash.read(entry),
      ],
      keyDocument = switch (json['keyDocument']) {
        null => null,
        final signed => Signed.of(signed),
      };

  /// Of the PC's words to the phone.
  final Marks marks;
  final List<Row> rows;

  /// The number each class gives next, 1 where none was given.
  final Map<EnvelopeClass, int> next;

  /// The time written into the last envelope to the PC.
  final int lastAt;
  final List<Waiting> waiting;

  /// The entries of the list that the PC said it acts by.
  final List<Hash> confirmed;

  /// The newest of the PC's key documents that was taken, null where it
  /// is the one of its entry.
  final Signed? keyDocument;

  int nextOf(EnvelopeClass envelopeClass) => next[envelopeClass] ?? 1;

  PeerState but({
    Marks? marks,
    List<Row>? rows,
    Map<EnvelopeClass, int>? next,
    int? lastAt,
    List<Waiting>? waiting,
    List<Hash>? confirmed,
    Signed? keyDocument,
  }) => PeerState(
    marks: marks ?? this.marks,
    rows: rows ?? this.rows,
    next: next ?? this.next,
    lastAt: lastAt ?? this.lastAt,
    waiting: waiting ?? this.waiting,
    confirmed: confirmed ?? this.confirmed,
    keyDocument: keyDocument ?? this.keyDocument,
  );

  Json get json => {
    'marks': marks.json,
    'rows': [for (final row in rows) row.json],
    'next': {for (final entry in next.entries) entry.key.name: entry.value},
    'lastAt': lastAt,
    'waiting': [for (final one in waiting) one.json],
    'confirmed': [for (final entry in confirmed) entry.text],
    'keyDocument': keyDocument?.json,
  };
}

abstract interface class PeerStore {
  Future<PeerState?> read(Hash peer);

  /// Stores all of it or nothing.
  Future<void> write(Hash peer, PeerState state);

  /// Forgets every PC.
  Future<void> clear();
}

/// The Keychain or the Keystore's storage, where a word that waits is read
/// by nothing outside the app.
class SecurePeerStore implements PeerStore {
  static const _storage = FlutterSecureStorage(
    aOptions: AndroidOptions(resetOnError: false),
    iOptions: IOSOptions(
      accessibility: KeychainAccessibility.first_unlock_this_device,
    ),
  );
  static const _prefix = 'peer.';

  @override
  Future<PeerState?> read(Hash peer) async {
    final kept = await _storage.read(key: '$_prefix${peer.text}');
    return kept == null ? null : PeerState.read(jsonDecode(kept) as Json);
  }

  @override
  Future<void> write(Hash peer, PeerState state) => _storage.write(
    key: '$_prefix${peer.text}',
    value: jsonEncode(state.json),
  );

  @override
  Future<void> clear() async {
    for (final key in [...(await _storage.readAll()).keys]) {
      if (key.startsWith(_prefix)) await _storage.delete(key: key);
    }
  }
}
