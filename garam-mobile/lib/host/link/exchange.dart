/// The phone's side of the envelopes it exchanges with the PCs that have
/// bots (specs/remote-devices §8 to §10): numbering, sealing, opening, and
/// sending again what a PC does not have. How an envelope travels is the
/// caller's.
library;

import 'package:garam_remote/garam_remote.dart';

import 'peer_state.dart';

/// A word of a PC that may be acted on.
typedef Heard = ({Hash from, Word word});

/// How many missing numbers one `resend` asks for.
const _asksAtOnce = 100;

class _Peer {
  _Peer(this.state) : numbers = Numbers(state.marks, state.rows);

  PeerState state;
  final Numbers numbers;

  /// The numbers of the waiting words that were given to garam on this
  /// connection.
  final sent = <int>{};

  Future<void> _last = Future.value();

  /// Runs [change] after those that began before it.
  Future<T> inTurn<T>(Future<T> Function() change) {
    final done = _last.then((_) => change());
    _last = done.then((_) {}, onError: (Object _) {});
    return done;
  }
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
    this.onEnded,
  });

  final String account;
  final Hash own;

  /// The list as it was last followed.
  final DeviceList Function() list;
  final SigningKey identity;

  /// The phone's receiving key of that number and suite.
  final AgreementKey? Function(int number, int suite) receiving;
  final PeerStore store;
  final int Function() now;

  /// Gives an envelope to garam. It throws where garam did not take it.
  final Future<void> Function(Envelope envelope) post;

  /// Told of a word that ended before the PC had it.
  final void Function(Hash to, Waiting word)? onEnded;

  final _peers = <Hash, Future<_Peer>>{};

  Future<_Peer> _peer(Hash id) => _peers[id] ??= store
      .read(id)
      .then((state) => _Peer(state ?? const PeerState()));

  /// The connection is new, so every waiting word is given again.
  Future<void> reconnected() async {
    for (final peer in _peers.values) {
      (await peer).sent.clear();
    }
  }

  /// The entries of the list that the PC [host] said it acts by.
  Future<List<Hash>> confirmed(Hash host) async =>
      (await _peer(host)).state.confirmed;

  /// What the PC [host] does not have yet.
  Future<List<Waiting>> waiting(Hash host) async =>
      (await _peer(host)).state.waiting;

  Future<T> _change<T>(
    _Peer peer,
    Hash id,
    ({PeerState state, T answer}) Function(PeerState state) change,
  ) => peer.inTurn(() async {
    final (:state, :answer) = change(peer.state);
    await store.write(id, state);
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
                  one.endingAt(at + EnvelopeClass.kept.lasts.inMilliseconds),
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
  }) async {
    final peer = await _peer(to);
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
    final word = Word(name, data: data, answers: answers);
    await _send(
      peer,
      to,
      word,
      envelopeClass: EnvelopeClass.live,
      number: number,
      at: at,
      until: at + EnvelopeClass.live.lasts.inMilliseconds,
    );
    if (again) await flush(to);
    return word.id;
  }

  /// Keeps a word that has to arrive until the PC says it has it, and
  /// gives it to garam. It is kept also where that fails.
  Future<RandomId> write(Hash to, String name, {Json? data}) async {
    final peer = await _peer(to);
    final id = RandomId.random();
    // Refused here rather than at every sending.
    Word(name, data: data, id: id).bytes;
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
    await flush(to);
    return id;
  }

  /// Gives garam every waiting word it did not take on this connection,
  /// oldest first, and stops at the first it does not take.
  Future<void> flush(Hash to) async {
    final peer = await _peer(to);
    for (final number in [for (final one in peer.state.waiting) one.number]) {
      if (peer.sent.contains(number)) continue;
      final stamped = await _change(peer, to, (state) {
        final stamp = _stamp(state);
        final one = stamp.state.waiting
            .where((one) => one.number == number)
            .firstOrNull;
        if (one == null) return (state: state, answer: null);
        final ending = one.until == 0
            ? one.endingAt(stamp.at + EnvelopeClass.kept.lasts.inMilliseconds)
            : one;
        final over = ending.until <= stamp.at;
        return (
          state: stamp.state.but(
            waiting: [
              for (final other in stamp.state.waiting)
                if (other.number != number) other else if (!over) ending,
            ],
          ),
          answer: (word: ending, at: stamp.at, again: stamp.again, over: over),
        );
      });
      if (stamped == null) continue;
      if (stamped.again) peer.sent.clear();
      final one = stamped.word;
      if (stamped.over) {
        onEnded?.call(to, one);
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
      } on Object {
        peer.sent.remove(number);
        rethrow;
      }
    }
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
    final device = devices.reachable(to);
    if (device == null) throw Refusal.recipient;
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

  /// Takes an envelope that came. It answers the word to act on, null where
  /// there is none. A [Refusal] drops the envelope; any other failure, as of
  /// a key that is locked, stores nothing, and the envelope is taken again
  /// later.
  Future<Heard?> take(Envelope envelope) async {
    final devices = list();
    // The recipient asks for a sender's numbers without waiting.
    final hosts = <Hash, _Peer>{
      for (final device in devices.devices)
        if (device.role.hosts && device.id != own)
          device.id: await _peer(device.id),
    };
    final recipient = Recipient(
      account: account,
      self: own,
      list: devices,
      key: receiving,
      numbers: (from) => hosts[from]!.numbers,
    );
    if (envelope.ciphertext == null) {
      final head = await recipient.ended(
        envelope,
        now(),
        (head, change) => _apply(hosts[head.from]!, head.from, change),
      );
      await _askAgain(hosts[head.from]!, head.from);
      return null;
    }
    final taken = await recipient.open(envelope, now(), (taken) async {
      final from = taken.head.from;
      await _apply(
        hosts[from]!,
        from,
        taken.change,
        word: taken.refused == null ? taken.word : null,
      );
    });
    final from = taken.head.from;
    final peer = hosts[from]!;
    final word = taken.refused == null ? taken.word : null;
    if (taken.head.envelopeClass == EnvelopeClass.kept) {
      // Also a word that came again: the PC has not heard that it is here.
      await _tell(peer, from, 'ack');
      await _askAgain(peer, from);
    }
    if (word == null) return null;
    if (word.name == 'resend') {
      await _resend(peer, from, word.data!);
      return null;
    }
    return (from: from, word: word);
  }

  /// Stores what an envelope of [from] changed, and what [word] did.
  Future<void> _apply(_Peer peer, Hash from, Change change, {Word? word}) =>
      _change(peer, from, (state) {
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
        switch (word?.name) {
          case 'receipt':
            waiting = [
              for (final one in waiting)
                if (one.id != word!.answers) one,
            ];
          case 'list.confirmed':
            final entry = Hash.read(word!.data!['entry']);
            if (!confirmed.contains(entry)) confirmed = [...confirmed, entry];
        }
        return (
          state: state.but(
            marks: change.marks,
            rows: rows.values.toList(),
            waiting: waiting,
            confirmed: confirmed,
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

  Future<void> _askAgain(_Peer peer, Hash to) async {
    final missing = peer.numbers.missing(_asksAtOnce);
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
      KeyDocument.next(held, next, account, device);
      await _change(
        peer,
        from,
        (state) => (state: state.but(keyDocument: next), answer: null),
      );
      peer.sent.clear();
    }
    if (data['numbers'] case final List<Object?> numbers) {
      peer.sent.removeAll(numbers);
    }
    await flush(from);
  }
}
