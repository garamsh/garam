/// The phone's side of the envelopes it exchanges with the PCs that have
/// bots (specs/remote-devices §8 to §10): numbering, sealing, opening, and
/// sending again what a PC does not have. How an envelope travels is the
/// caller's.
library;

import 'dart:async';

import 'package:garam_remote/garam_remote.dart';

import 'peer_state.dart';

/// A word of a PC that was taken, with the number and the time of the
/// envelope it came in.
typedef Heard = ({
  Hash from,
  Word word,
  int at,
  int number,
  EnvelopeClass envelopeClass,
});

/// Thrown by a post where garam is known not to have the envelope.
final class NotTaken implements Exception {
  const NotTaken([this.cause]);

  final Object? cause;

  @override
  String toString() => 'garam did not take it: $cause';
}

/// Whether an envelope refused so may be taken later, so that it is left
/// with garam. Any other refused one is dropped.
bool mayPass(Refusal refusal) =>
    refusal == Refusal.clock ||
    refusal == Refusal.listUnknown ||
    // Until the PC has sealed it to a key that is here.
    refusal == Refusal.key ||
    // It is another device's of this account, which may still take it.
    refusal == Refusal.recipient;

/// How many missing numbers one `resend` asks for.
const _asksAtOnce = 100;

/// The largest number a word holds, at which its size is checked.
const _largest = 9007199254740991;

/// Runs what it is given one after another.
class _Line {
  Future<void> _last = Future.value();

  Future<T> run<T>(Future<T> Function() change) {
    final done = _last.then((_) => change());
    _last = done.then((_) {}, onError: (Object _) {});
    return done;
  }
}

class _Peer {
  _Peer(this.state) : numbers = Numbers(state.marks, state.rows);

  PeerState state;
  final Numbers numbers;

  /// The numbers of the waiting words that were given to garam on this
  /// connection.
  final sent = <int>{};

  /// For what changes what is kept.
  final stored = _Line();

  /// For what is numbered and given to garam, so that a PC gets its
  /// numbers in their order.
  final sending = _Line();
}

class Exchange {
  Exchange({
    required this.account,
    required this.own,
    required this.list,
    required this.identity,
    required this.receiving,
    required this.store,
    required this.now,
    required this.post,
    required this.follow,
    this.onEnded,
    this.onSend,
  }) : _since = store.cleared;

  final String account;
  final Hash own;

  /// The list as it was last followed.
  final DeviceList Function() list;
  final SigningKey identity;

  /// The phone's receiving key of that number and suite.
  final AgreementKey? Function(int number, int suite) receiving;
  final PeerStore store;
  final int Function() now;

  /// Gives an envelope to garam. It throws where garam did not say it has
  /// it: [NotTaken] where it is known not to have it.
  final Future<void> Function(Envelope envelope) post;

  /// Takes what was added to the list, after which [list] answers it.
  final Future<void> Function() follow;

  /// Told of a word that ended without a receipt. Where [mayHaveArrived]
  /// is false the PC does not have it, and else nobody knows.
  final void Function(Hash to, Waiting word, {required bool mayHaveArrived})?
  onEnded;

  /// Told of a `send.value` as it was opened, ahead of its word: an
  /// approval is made from that alone.
  final void Function(Hash from, RandomId answers, SendRequest request)? onSend;

  /// Nothing is written once the phone was forgotten after this.
  final int _since;

  final _peers = <Hash, Future<_Peer>>{};

  Future<_Peer> _peer(Hash id) => _peers[id] ??= _load(id);

  Future<_Peer> _load(Hash id) async {
    try {
      final kept = await store.read(id);
      // What another ID of this phone kept is nothing of this one's.
      return _Peer(
        kept == null || kept.own != own ? PeerState(own: own) : kept,
      );
    } on Object {
      // Read again the next time.
      unawaited(_peers.remove(id));
      rethrow;
    }
  }

  /// The connection is new, so every waiting word is given again.
  Future<void> reconnected() async {
    for (final peer in _peers.values.toList()) {
      (await peer).sent.clear();
    }
  }

  /// The entries of the list that the PC [host] said it acts by.
  Future<List<Hash>> confirmed(Hash host) async =>
      (await _peer(host)).state.confirmed;

  /// What the PC [host] does not have yet.
  Future<List<Waiting>> waiting(Hash host) async =>
      (await _peer(host)).state.waiting;

  /// The kept and latest words of the PC [host] that were not said to be
  /// [done], in the order they came: those the app ended before acting on
  /// among them.
  Future<List<Heard>> unhandled(Hash host) async => [
    for (final one in (await _peer(host)).state.inbox)
      (
        from: host,
        word: one.word,
        at: one.at,
        number: one.number,
        envelopeClass: one.envelopeClass,
      ),
  ];

  /// What the word [id] of the PC [host] asks has been stored.
  Future<void> done(Hash host, RandomId id) async => _change(
    await _peer(host),
    host,
    (state) => (
      state: state.but(
        inbox: [
          for (final one in state.inbox)
            if (one.id != id) one,
        ],
      ),
      answer: null,
    ),
  );

  Future<T> _change<T>(
    _Peer peer,
    Hash id,
    ({PeerState state, T answer}) Function(PeerState state) change,
  ) => peer.stored.run(() async {
    final (:state, :answer) = change(peer.state);
    await store.write(id, state, since: _since);
    peer.state = state;
    return answer;
  });

  /// The time of the next envelope, and whether the clock had been wrong,
  /// which gives every waiting word a new end.
  ({PeerState state, int at, bool again}) _stamp(PeerState state) {
    final (:at, :again) = nextAt(state.lastAt, now());
    return (
      state: state.but(
        lastAt: at,
        waiting: again
            ? [
                for (final one in state.waiting)
                  one.but(until: at + EnvelopeClass.kept.lasts.inMilliseconds),
              ]
            : null,
      ),
      at: at,
      again: again,
    );
  }

  /// Sends a word that is worth something now, once, and answers its ID,
  /// which an answer names. Nothing keeps it.
  Future<RandomId> say(
    Hash to,
    String name, {
    Json? data,
    RandomId? answers,
    RandomId? id,
  }) async {
    final peer = await _peer(to);
    return peer.sending.run(() async {
      final (number, at, again) = await _change(peer, to, (state) {
        final number = state.nextOf(EnvelopeClass.live);
        final stamped = _stamp(state);
        return (
          state: stamped.state.but(
            next: {...state.next, EnvelopeClass.live: number + 1},
          ),
          answer: (number, stamped.at, stamped.again),
        );
      });
      if (again) peer.sent.clear();
      final word = Word(name, data: data, answers: answers, id: id);
      await _send(
        peer,
        to,
        word,
        envelopeClass: EnvelopeClass.live,
        number: number,
        at: at,
        until: at + EnvelopeClass.live.lasts.inMilliseconds,
      );
      if (again) await _flush(peer, to);
      return word.id;
    });
  }

  /// Keeps a word that has to arrive until the PC says it has it, and
  /// gives it to garam. It answers the word's ID once it is kept, also
  /// where garam did not take it. It is refused where it could never be
  /// sent.
  Future<RandomId> write(Hash to, String name, {Json? data}) async {
    final peer = await _peer(to);
    final id = RandomId.random();
    final word = Word(
      name,
      data: data,
      id: id,
      received: _largest,
      oldest: _largest,
    )..bytes;
    final (from, device) = _ends(to);
    word.checkSaidBy(from, device, EnvelopeClass.kept);
    await _change(peer, to, (state) {
      final number = state.nextOf(EnvelopeClass.kept);
      return (
        state: state.but(
          next: {...state.next, EnvelopeClass.kept: number + 1},
          waiting: [
            ...state.waiting,
            Waiting(number: number, id: id, name: name, data: data),
          ],
        ),
        answer: null,
      );
    });
    try {
      await flush(to);
    } on Exception {
      // It waits, and is given again on the next connection.
    }
    return id;
  }

  /// Gives garam every waiting word it did not take on this connection,
  /// oldest first, and stops at the first it does not take.
  Future<void> flush(Hash to) async {
    final peer = await _peer(to);
    await peer.sending.run(() => _flush(peer, to));
  }

  Future<void> _flush(_Peer peer, Hash to) async {
    for (final number in [for (final one in peer.state.waiting) one.number]) {
      if (peer.sent.contains(number)) continue;
      final stamped = await _change(peer, to, (state) {
        final stamp = _stamp(state);
        final one = stamp.state.waiting
            .where((one) => one.number == number)
            .firstOrNull;
        if (one == null) return (state: state, answer: null);
        final ending = one.until == 0
            ? one.but(until: stamp.at + EnvelopeClass.kept.lasts.inMilliseconds)
            : one;
        final over = ending.until <= stamp.at;
        return (
          state: stamp.state.but(
            waiting: [
              for (final other in stamp.state.waiting)
                if (other.number != number)
                  other
                // Stored as tried before garam is given it.
                else if (!over)
                  ending.but(tried: true),
            ],
          ),
          answer: (word: ending, at: stamp.at, again: stamp.again, over: over),
        );
      });
      if (stamped == null) continue;
      if (stamped.again) peer.sent.clear();
      final one = stamped.word;
      if (stamped.over) {
        onEnded?.call(to, one, mayHaveArrived: one.tried);
        continue;
      }
      peer.sent.add(number);
      try {
        await _send(
          peer,
          to,
          Word(one.name, data: one.data, id: one.id),
          envelopeClass: EnvelopeClass.kept,
          number: number,
          at: stamped.at,
          until: one.until,
        );
      } on Object catch (error) {
        peer.sent.remove(number);
        if (error is NotTaken && !one.tried) {
          await _change(
            peer,
            to,
            (state) => (
              state: state.but(
                waiting: [
                  for (final other in state.waiting)
                    other.number == number ? other.but(tried: false) : other,
                ],
              ),
              answer: null,
            ),
          );
        }
        rethrow;
      }
    }
  }

  /// This phone and the device [to], as the list has them.
  (Device, Device) _ends(Hash to) {
    final devices = list();
    final from = devices.reachable(own);
    if (from == null) throw Refusal.sender;
    final device = devices.reachable(to);
    if (device == null) throw Refusal.recipient;
    return (from, device);
  }

  Future<void> _send(
    _Peer peer,
    Hash to,
    Word word, {
    required EnvelopeClass envelopeClass,
    required int number,
    required int at,
    required int until,
  }) async {
    final devices = list();
    final (from, device) = _ends(to);
    final document = KeyDocument.read(
      peer.state.keyDocument ?? device.keyDocument,
      account,
      device,
    );
    final (:suite, :key) = document.choose(device);
    final state = peer.state;
    final written = Word(
      word.name,
      id: word.id,
      answers: word.answers,
      data: word.data,
      received: state.marks.through,
      oldest: state.waiting.isEmpty
          ? state.nextOf(EnvelopeClass.kept)
          : state.waiting.first.number,
    );
    // By the roles and kinds of the two, as the PC checks it.
    written.checkSaidBy(from, device, envelopeClass);
    await post(
      await seal(
        Head(
          account: account,
          at: at,
          envelopeClass: envelopeClass,
          from: own,
          key: key.number,
          list: devices.newest,
          number: number,
          suite: suite,
          to: to,
          until: until,
        ),
        written.bytes,
        key.key,
        identity,
      ),
    );
  }

  /// Asks the PC [host] for the kept words that neither came nor ended, up
  /// to [last], the last number garam says it has of that PC.
  Future<void> askMissing(Hash host, int last) async =>
      _askAgain(await _peer(host), host, last: last);

  /// Takes an envelope that came. It answers the word to act on, null where
  /// there is none. A kept or latest one is stored with its number and stays
  /// in [unhandled] until it is said to be [done]. A [Refusal] stores nothing,
  /// and [mayPass] says whether the envelope may be taken later; any other
  /// failure, as of a key that is locked, leaves it to be taken again.
  Future<Heard?> take(Envelope envelope) async {
    try {
      return await _take(envelope);
    } on Refusal catch (refusal) {
      if (refusal != Refusal.listUnknown) rethrow;
      // It names an entry that may be there to be taken.
      await follow();
      return _take(envelope);
    }
  }

  Future<Heard?> _take(Envelope envelope) async {
    final devices = list();
    // The recipient asks for a sender's numbers without waiting.
    final hosts = <Hash, _Peer>{};
    final unread = <Hash, Exception>{};
    for (final device in devices.devices) {
      if (!device.role.hosts || device.id == own) continue;
      try {
        hosts[device.id] = await _peer(device.id);
      } on Exception catch (error) {
        // It stops what that PC says, and no other's.
        unread[device.id] = error;
      }
    }
    final recipient = Recipient(
      account: account,
      self: own,
      list: devices,
      key: receiving,
      numbers: (from) => hosts[from]?.numbers ?? (throw unread[from]!),
    );
    // The sender may have been removed while this waited.
    void stillListed(Hash from) {
      if (list().reachable(from) == null) throw Refusal.sender;
    }

    if (envelope.ciphertext == null) {
      final head = await recipient.ended(envelope, now(), (head, change) {
        stillListed(head.from);
        return _apply(hosts[head.from]!, head, change);
      });
      await _askAgain(hosts[head.from]!, head.from);
      return null;
    }
    final taken = await recipient.open(envelope, now(), (taken) async {
      stillListed(taken.head.from);
      await _apply(
        hosts[taken.head.from]!,
        taken.head,
        taken.change,
        word: taken.refused == null ? taken.word : null,
      );
    });
    final head = taken.head;
    final from = head.from;
    final peer = hosts[from]!;
    final word = taken.refused == null ? taken.word : null;
    if (head.envelopeClass == EnvelopeClass.kept) {
      // Also a word that came again: the PC has not heard that it is here.
      await _tell(peer, from, 'ack');
      await _askAgain(peer, from);
    }
    if (word == null) return null;
    // Given on as any other: a live number that nobody sees reads as lost.
    if (word.name == 'resend') await _resend(peer, from, word.data!);
    if (word.name == 'send.value') {
      onSend?.call(from, word.answers!, SendRequest.of(taken));
    }
    return (
      from: from,
      word: word,
      at: head.at,
      number: head.number,
      envelopeClass: head.envelopeClass!,
    );
  }

  /// Stores what an envelope changed, and what [word] did.
  Future<void> _apply(_Peer peer, Head head, Change change, {Word? word}) =>
      _change(peer, head.from, (state) {
        final rows = {
          for (final row in state.rows) row.number: row,
          for (final row in change.put) row.number: row,
        };
        change.forget.forEach(rows.remove);
        var waiting = [
          for (final one in state.waiting)
            if (one.number > change.marks.received) one,
        ];
        var confirmed = state.confirmed;
        var inbox = state.inbox;
        switch (word?.name) {
          case 'list.confirmed':
            final entry = Hash.read(word!.data!['entry']);
            if (!confirmed.contains(entry)) confirmed = [...confirmed, entry];
          case null:
            break;
          case final name:
            if (name == 'receipt') {
              waiting = [
                for (final one in waiting)
                  if (one.id != word!.answers) one,
              ];
            }
            if (head.envelopeClass != EnvelopeClass.live) {
              inbox = [
                for (final one in inbox)
                  // A later latest word holds all an earlier one did.
                  if (head.envelopeClass != EnvelopeClass.latest ||
                      one.envelopeClass != EnvelopeClass.latest ||
                      one.name != name)
                    one,
                Received(
                  number: head.number,
                  at: head.at,
                  id: word!.id,
                  name: name,
                  envelopeClass: head.envelopeClass!,
                  answers: word.answers,
                  data: word.data,
                ),
              ];
            }
        }
        return (
          state: state.but(
            marks: change.marks,
            rows: rows.values.toList(),
            waiting: waiting,
            confirmed: confirmed,
            inbox: inbox,
          ),
          answer: null,
        );
      });

  /// Says a word that a later one makes up for where it is lost.
  Future<void> _tell(_Peer peer, Hash to, String name, {Json? data}) async {
    try {
      await say(to, name, data: data);
    } on Exception {
      // The PC sends again what it does not hear of.
    }
  }

  Future<void> _askAgain(_Peer peer, Hash to, {int last = 0}) async {
    final missing = peer.numbers.missing(_asksAtOnce, last: last);
    if (missing.isNotEmpty) {
      await _tell(peer, to, 'resend', data: {'numbers': missing});
    }
  }

  /// Sends again what the PC asks for, sealed to its newer key where it
  /// gave one.
  Future<void> _resend(_Peer peer, Hash from, Json data) async {
    if (data['keyDocument'] case final given?) {
      final device = list().reachable(from)!;
      final held = peer.state.keyDocument ?? device.keyDocument;
      final next = Signed.of(given);
      final KeyDocument newest;
      try {
        newest = KeyDocument.next(held, next, account, device);
      } on Refusal {
        return;
      }
      await _change(
        peer,
        from,
        (state) => (state: state.but(keyDocument: next), answer: null),
      );
      // Sealed once more to the key it lacks, it would be asked for once
      // more.
      if (newest.choose(device).key.number == data['oldKey']) return;
      if (toBase64(held.document) != toBase64(next.document)) peer.sent.clear();
    }
    if (data['numbers'] case final List<Object?> numbers) {
      peer.sent.removeAll(numbers);
    }
    try {
      await flush(from);
    } on Exception {
      // The word that asked was taken; the next connection gives them.
    }
  }
}
