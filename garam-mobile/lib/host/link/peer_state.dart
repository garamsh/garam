/// What the phone keeps of each PC it exchanges envelopes with
/// (specs/remote-devices §9): the numbers it takes and gives, the words
/// that PC does not have yet, and what it confirmed of the list. All of
/// one PC is written at once, so that a number and what came with it are
/// stored together.
library;

import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'dart:typed_data';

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
    this.tried = false,
  });

  Waiting.read(Json json)
    : number = json['number']! as int,
      id = RandomId.read(json['id']),
      name = json['name']! as String,
      data = json['data'] as Json?,
      until = json['until']! as int,
      tried = json['tried']! as bool;

  final int number;
  final RandomId id;
  final String name;
  final Json? data;

  /// When it ends, 0 until it is first sealed.
  final int until;

  /// Whether garam may have been given it, so that the PC may have it.
  final bool tried;

  Waiting but({int? until, bool? tried}) => Waiting(
    number: number,
    id: id,
    name: name,
    data: data,
    until: until ?? this.until,
    tried: tried ?? this.tried,
  );

  Json get json => {
    'number': number,
    'id': id.text,
    'name': name,
    'data': data,
    'until': until,
    'tried': tried,
  };
}

/// A kept or latest word of the PC that was taken and not yet acted on,
/// stored with its number so that the app ending between the two loses
/// neither.
final class Received {
  const Received({
    required this.number,
    required this.at,
    required this.id,
    required this.name,
    this.envelopeClass = EnvelopeClass.kept,
    this.answers,
    this.data,
  });

  Received.read(Json json)
    : number = json['number']! as int,
      at = json['at']! as int,
      id = RandomId.read(json['id']),
      name = json['name']! as String,
      envelopeClass = EnvelopeClass.values.byName(json['class']! as String),
      answers = switch (json['answers']) {
        null => null,
        final id => RandomId.read(id),
      },
      data = json['data'] as Json?;

  /// The number and the time of the envelope it came in.
  final int number, at;
  final RandomId id;
  final String name;
  final EnvelopeClass envelopeClass;
  final RandomId? answers;
  final Json? data;

  Word get word => Word(name, id: id, answers: answers, data: data);

  Json get json => {
    'number': number,
    'at': at,
    'id': id.text,
    'name': name,
    'class': envelopeClass.name,
    'answers': answers?.text,
    'data': data,
  };
}

final class PeerState {
  const PeerState({
    required this.own,
    this.marks = const Marks(),
    this.rows = const [],
    this.next = const {},
    this.lastAt = 0,
    this.waiting = const [],
    this.inbox = const [],
    this.confirmed = const [],
    this.keyDocument,
  });

  PeerState.read(Json json)
    : own = Hash.read(json['own']),
      marks = Marks.read(json['marks']! as Json),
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
      inbox = [
        for (final one in json['inbox']! as List<Object?>)
          Received.read(one! as Json),
      ],
      confirmed = [
        for (final entry in json['confirmed']! as List<Object?>)
          Hash.read(entry),
      ],
      keyDocument = switch (json['keyDocument']) {
        null => null,
        final signed => Signed.of(signed),
      };

  /// The phone's ID as it was. What another ID kept is nothing of this
  /// phone's: it was approved anew since.
  final Hash own;

  /// Of the PC's words to the phone.
  final Marks marks;
  final List<Row> rows;

  /// The number each class gives next, 1 where none was given.
  final Map<EnvelopeClass, int> next;

  /// The time written into the last envelope to the PC.
  final int lastAt;
  final List<Waiting> waiting;
  final List<Received> inbox;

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
    List<Received>? inbox,
    List<Hash>? confirmed,
    Signed? keyDocument,
  }) => PeerState(
    own: own,
    marks: marks ?? this.marks,
    rows: rows ?? this.rows,
    next: next ?? this.next,
    lastAt: lastAt ?? this.lastAt,
    waiting: waiting ?? this.waiting,
    inbox: inbox ?? this.inbox,
    confirmed: confirmed ?? this.confirmed,
    keyDocument: keyDocument ?? this.keyDocument,
  );

  Json get json => {
    'own': own.text,
    'marks': marks.json,
    'rows': [for (final row in rows) row.json],
    'next': {for (final entry in next.entries) entry.key.name: entry.value},
    'lastAt': lastAt,
    'waiting': [for (final one in waiting) one.json],
    'inbox': [for (final one in inbox) one.json],
    'confirmed': [for (final entry in confirmed) entry.text],
    'keyDocument': keyDocument?.json,
  };
}

/// What was kept of a PC is there and cannot be read. Nothing is said to
/// or taken from it by numbers that begin again: the phone is linked anew.
final class StateLost implements Exception {
  const StateLost();

  @override
  String toString() => 'what was kept of a PC cannot be read';
}

/// The phone was forgotten since this began to use the store.
final class StateForgotten implements Exception {
  const StateForgotten();

  @override
  String toString() => 'the phone was forgotten';
}

abstract interface class PeerStore {
  /// How often the store was cleared, which a writer reads as it begins.
  int get cleared;

  /// Null where nothing was kept of the PC. Throws [StateLost].
  Future<PeerState?> read(Hash peer);

  /// Stores all of it or nothing, and returns once it is stored. It throws
  /// [StateForgotten] where the store was cleared since [since].
  Future<void> write(Hash peer, PeerState state, {required int since});

  /// Forgets every PC.
  Future<void> clear();
}

/// Two files for each PC in a directory of the app that no backup takes,
/// sealed by a key in the Keychain or the Keystore's storage and written
/// over in turn. Dart flushes a file but no directory, so a rename might
/// not be there after the power went, and the file before it would give a
/// number twice. A file half written does not open, and the other one is
/// the last that was stored; the first write fills both, so that one first
/// file that does not open was never stored. A file of a format this app
/// does not know is of a later one, and the older file beside it would
/// give numbers twice. What [write] returns after is on disk: the
/// storage's own values are written after it answers.
class FilePeerStore implements PeerStore {
  FilePeerStore(this.directory);

  final Future<Directory> Function() directory;

  static const _storage = FlutterSecureStorage(
    aOptions: AndroidOptions(resetOnError: false),
    iOptions: IOSOptions(
      accessibility: KeychainAccessibility.first_unlock_this_device,
    ),
  );
  static const _keyName = 'peer-key';
  static const _format = 1;

  /// One line for every instance, so that no write comes after a clear
  /// that began before it.
  static Future<void> _last = Future.value();
  static var _cleared = 0;

  static Future<T> _inTurn<T>(Future<T> Function() change) {
    final done = _last.then((_) => change());
    _last = done.then((_) {}, onError: (Object _) {});
    return done;
  }

  @override
  int get cleared => _cleared;

  Future<List<File>> _files(Hash peer) async {
    final path = '${(await directory()).path}/${peer.text}';
    return [File('$path.0'), File('$path.1')];
  }

  Future<Uint8List?> _key() async {
    final kept = await _storage.read(key: _keyName);
    return kept == null ? null : base64Decode(kept);
  }

  Future<Uint8List> _newKey() async {
    // A new key would open nothing of what is here.
    final kept = await directory();
    if (await kept.exists() && !await kept.list().isEmpty) {
      throw const StateLost();
    }
    final random = Random.secure();
    final made = base64Encode([
      for (var i = 0; i < atRestKeyBytes; i++) random.nextInt(256),
    ]);
    await _storage.write(key: _keyName, value: made);
    if (await _storage.read(key: _keyName) != made) throw const StateLost();
    return base64Decode(made);
  }

  /// The later of the PC's two files that opens, with the file it is in,
  /// null where neither is there.
  Future<({File file, int turn, Json state})?> _latest(
    Hash peer,
    Uint8List? key,
  ) async {
    ({File file, int turn, Json state})? latest;
    final files = await _files(peer);
    final there = <String>[];
    for (final file in files) {
      if (!await file.exists()) continue;
      there.add(file.path);
      final bytes = await file.readAsBytes();
      // Nothing, or zeros where the power went before the bytes did.
      if (bytes.isEmpty || bytes[0] == 0) continue;
      if (bytes[0] != _format) throw const StateLost();
      if (key == null) continue;
      final opened = openAtRest(key, utf8.encode(peer.text), bytes.sublist(1));
      if (opened == null) continue;
      final json = jsonDecode(utf8.decode(opened)) as Json;
      final turn = json['turn']! as int;
      if (latest == null || turn > latest.turn) {
        latest = (file: file, turn: turn, state: json['state']! as Json);
      }
    }
    if (latest != null || there.isEmpty) return latest;
    final firstWrite = there.length == 1 && there.single == files.first.path;
    if (key == null || !firstWrite) throw const StateLost();
    return null;
  }

  @override
  Future<PeerState?> read(Hash peer) => _inTurn(() async {
    final latest = await _latest(peer, await _key());
    return latest == null ? null : PeerState.read(latest.state);
  });

  @override
  Future<void> write(Hash peer, PeerState state, {required int since}) =>
      _inTurn(() async {
        if (since != _cleared) throw const StateForgotten();
        final key = await _key() ?? await _newKey();
        final latest = await _latest(peer, key);
        final sealed = sealAtRest(
          key,
          utf8.encode(peer.text),
          utf8.encode(
            jsonEncode({'turn': (latest?.turn ?? 0) + 1, 'state': state.json}),
          ),
        );
        // Over the one that is not the latest, and both the first time.
        final files = await _files(peer);
        final next = switch (latest?.file.path) {
          null => files,
          final path => [path == files.first.path ? files.last : files.first],
        };
        for (final file in next) {
          final open = await file.open(mode: FileMode.write);
          try {
            await open.writeFrom([_format, ...sealed]);
            await open.flush();
          } finally {
            await open.close();
          }
        }
      });

  @override
  Future<void> clear() {
    // At once, so that no write that follows is taken.
    _cleared++;
    return _inTurn(() async {
      final kept = await directory();
      if (await kept.exists()) {
        await for (final file in kept.list()) {
          await file.delete();
        }
      }
      await _storage.delete(key: _keyName);
    });
  }
}
