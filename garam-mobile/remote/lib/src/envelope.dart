import 'dart:math';
import 'dart:typed_data';

import 'boringssl.dart';
import 'codec.dart';
import 'device.dart';
import 'device_list.dart';
import 'document.dart';
import 'hpke.dart';
import 'key_document.dart';
import 'keys.dart';
import 'numbers.dart';
import 'refusal.dart';
import 'word.dart';

/// What garam reads of an envelope, and what its sender signs.
final class Head {
  Head({
    required this.account,
    required this.at,
    required EnvelopeClass envelopeClass,
    required this.from,
    required this.key,
    required this.list,
    required this.number,
    required this.suite,
    required this.to,
    required this.until,
  }) : className = envelopeClass.name;

  Head._read(Members members)
    : account = members.text('account'),
      at = members.integer('at'),
      className = members.text('class'),
      from = members.hash('from'),
      key = members.integer('key'),
      list = members.hash('list'),
      number = members.integer('number'),
      suite = members.integer('suite'),
      to = members.hash('to'),
      until = members.integer('until') {
    members.version();
  }

  final String account;
  final int at;
  final String className;
  final Hash from;

  /// The number of the recipient's receiving key.
  final int key;

  /// The hash of the last entry the sender took.
  final Hash list;
  final int number;
  final int suite;
  final Hash to;

  /// When it ends, 0 for one of the class latest without end.
  final int until;

  /// Null for a class that is not known.
  EnvelopeClass? get envelopeClass =>
      EnvelopeClass.values.asNameMap()[className];

  Json get _json => {
    'account': account,
    'at': at,
    'class': className,
    'from': from.text,
    'key': key,
    'list': list.text,
    'number': number,
    'suite': suite,
    'to': to.text,
    'until': until,
    'v': version,
  };

  /// What HPKE binds the ciphertext to: the head without what sealing
  /// adds to it.
  Uint8List get _info => Purpose.seal.input([encode(_json)]);

  /// Refuses a head whose times or number its class does not allow at
  /// [now].
  void checkTimes(int now) {
    final lasts = envelopeClass?.lasts.inMilliseconds;
    if (lasts == null ||
        number < 1 ||
        until == 0 && envelopeClass != EnvelopeClass.latest ||
        until != 0 && (until <= at || until - at > lasts)) {
      throw Refusal.envelopeClass;
    }
    if (at > now + clockTolerance.inMilliseconds) throw Refusal.clock;
    if (until != 0 && isPast(until, now)) throw Refusal.ended;
  }
}

/// One sealed word as it travels.
final class Envelope {
  Envelope({required this.head, required this.signature, this.ciphertext});

  Envelope._read(Members members)
    : head = members.bytes('head'),
      signature = members.bytes('signature'),
      ciphertext = members.maybe('ciphertext', members.bytes);

  /// Reads one as it travels. A member that is not known is passed over
  /// (Section 8.3).
  static Envelope of(Object? value) => Members.some(value, Envelope._read);

  final Uint8List head, signature;

  /// Missing where garam deleted it at the envelope's end.
  final Uint8List? ciphertext;

  Json get json => {
    'head': toBase64(head),
    'signature': toBase64(signature),
    if (ciphertext case final ciphertext?) 'ciphertext': toBase64(ciphertext),
  };
}

/// The sizes a word is padded to.
const _bodySizes = [1024, 4096, 16384, 65536];

/// Seals [word] to the public key [key] under [head], and signs it.
Future<Envelope> seal(
  Head head,
  Uint8List word,
  Uint8List key,
  SigningKey identity,
) async {
  final aead = aeadOf(head.suite);
  if (aead == null) throw Refusal.suite;
  final body = _pad(word);
  final sealed = sealHpke(
    aead,
    recipient: key,
    info: head._info,
    aad: Uint8List(0),
    plaintext: body,
  );
  body.wipe();
  if (sealed == null) throw Refusal.key;
  final signed = await Signed.sign(Purpose.envelope, {
    ...head._json,
    'ciphertextHash': Hash.of(sha256(sealed.ciphertext)).text,
    'enc': toBase64(sealed.enc),
  }, identity);
  return Envelope(
    head: signed.document,
    signature: signed.signature,
    ciphertext: sealed.ciphertext,
  );
}

Uint8List _pad(Uint8List word) {
  final size = _bodySizes.where((size) => word.length <= size - 4).firstOrNull;
  if (size == null) throw Refusal.size;
  final body = Uint8List(size)..setAll(4, word);
  ByteData.sublistView(body).setUint32(0, word.length);
  return body;
}

Uint8List _unpad(Uint8List body) {
  final length = ByteData.sublistView(body).getUint32(0);
  if (length > body.length - 4) throw Refusal.open;
  final word = body.sublist(4, 4 + length);
  if (body.skip(4 + length).any((byte) => byte != 0) ||
      _pad(word).length != body.length) {
    throw Refusal.open;
  }
  return word;
}

/// An envelope that was opened. Its number is used, also where the word is
/// refused.
final class Taken {
  Taken._(this.head, this.id, this.change, this._word, this.refused);

  final Head head;

  /// The word's, null where none could be read. It is there for a refused
  /// word too, so that a receipt can name it.
  final RandomId? id;

  /// To be stored whatever the word is.
  final Change change;

  final Word? _word;

  /// Why the word may not be acted on, null where it may.
  /// [Refusal.again] says that it was taken before: the caller finds the
  /// receipt it gave by the sender and the number, and gives it again.
  /// Every other is the reason a receipt or an answer refuses it with.
  final Refusal? refused;

  /// What the envelope says, where it may be acted on.
  Word get word => refused == null ? _word! : throw refused!;
}

/// A head that was checked, and the two devices it is of.
typedef _Checked = ({
  Head head,
  Uint8List enc,
  Hash ciphertextHash,
  Device from,
  Device self,
});

/// A device that opens what is sealed to it.
final class Recipient {
  Recipient({
    required this.account,
    required this.self,
    required this.list,
    required this.key,
    required this.numbers,
  });

  final String account;
  final Hash self;
  final DeviceList list;

  /// Answers this device's receiving key of that number and suite, null for
  /// one it does not have.
  final AgreementKey? Function(int number, int suite) key;

  /// Answers what is kept of a sender: the same object each time, a new one
  /// where nothing is kept yet.
  final Numbers Function(Hash from) numbers;

  /// Checks [envelope] in the order of the specification and opens it, by
  /// the clock [now] in milliseconds. Where it is refused, the envelope is
  /// dropped and nothing is stored.
  ///
  /// Else [store] stores in one transaction [Taken.change], what the word
  /// did, and for a kept word the receipt, beside the row of its number. It
  /// throws where nothing was stored: then nothing was taken, and the
  /// envelope is opened anew. Until [store] is done no other envelope of
  /// that sender is opened, so it waits for none.
  Future<Taken> open(
    Envelope envelope,
    int now,
    Future<void> Function(Taken taken) store,
  ) async {
    final ciphertext = envelope.ciphertext;
    if (ciphertext == null ||
        !_bodySizes.contains(ciphertext.length - aeadTagBytes)) {
      throw Refusal.size;
    }
    final checked = _check(envelope);
    final head = checked.head;
    if (checked.ciphertextHash != Hash.of(sha256(ciphertext))) {
      throw Refusal.ciphertext;
    }
    head.checkTimes(now);
    final numbers = this.numbers(head.from);
    return numbers.inLine(() async {
      final taken = await _take(checked, ciphertext, numbers, now);
      await store(taken);
      numbers.apply(taken.change);
      return taken;
    });
  }

  /// The checks from the number on, and the opening.
  Future<Taken> _take(
    _Checked checked,
    Uint8List ciphertext,
    Numbers numbers,
    int now,
  ) async {
    final head = checked.head;
    var marks = numbers.marks;
    switch (head.envelopeClass!) {
      case EnvelopeClass.live:
        if (head.number <= marks.live) throw Refusal.seen;
        marks = marks.but(live: head.number);
      case EnvelopeClass.latest:
        if (head.number <= marks.latest) throw Refusal.seen;
        marks = marks.but(latest: head.number);
      case EnvelopeClass.kept:
        break;
    }
    final private = key(head.key, head.suite);
    if (private == null) throw Refusal.key;
    final body = await openHpke(
      aeadOf(head.suite)!,
      recipient: private,
      enc: checked.enc,
      info: head._info,
      aad: Uint8List(0),
      ciphertext: ciphertext,
    );
    if (body == null) throw Refusal.open;
    // The sender may have been removed while this waited.
    if (list.reachable(head.from) == null) throw Refusal.sender;
    final (:word, :id, :received, :oldest, refused: unread) = readWord(
      _unpad(body),
    );
    var refused = unread;
    if (word != null) {
      try {
        word.checkSaidBy(checked.from, checked.self, head.envelopeClass!);
      } on Refusal catch (refusal) {
        refused = refusal;
      }
    }
    var put = <Row>[];
    if (head.envelopeClass == EnvelopeClass.kept) {
      final taken = numbers.take(head.number, head.until, id);
      put = taken.put;
      refused = taken.refused ?? refused;
    }
    final change = numbers.settle(
      marks.but(received: max(marks.received, received)),
      put,
      oldest: oldest,
      now: now,
    );
    return Taken._(head, id, change, word, refused);
  }

  /// Checks the head of a kept envelope whose ciphertext garam deleted,
  /// and answers the change that ends its number. It is the only way to
  /// end one but the oldest number a word names. A head that could still
  /// come with its ciphertext is refused with [Refusal.notEnded]. [store]
  /// stores the change as that of [open].
  Future<Head> ended(
    Envelope envelope,
    int now,
    Future<void> Function(Head head, Change change) store,
  ) async {
    if (envelope.ciphertext != null) throw Refusal.size;
    final head = _check(envelope).head;
    if (head.envelopeClass != EnvelopeClass.kept) throw Refusal.envelopeClass;
    try {
      head.checkTimes(now);
      throw Refusal.notEnded;
    } on Refusal catch (refusal) {
      if (refusal != Refusal.ended) rethrow;
    }
    final numbers = this.numbers(head.from);
    return numbers.inLine(() async {
      final put = numbers.end(head.number, head.until);
      final change = numbers.settle(numbers.marks, put, oldest: 0, now: now);
      await store(head, change);
      numbers.apply(change);
      return head;
    });
  }

  /// What an envelope and a head alone have to keep alike: the checks up
  /// to the suite, but for the size.
  _Checked _check(Envelope envelope) {
    final (:head, :enc, :ciphertextHash) = decode(
      envelope.head,
      (members) => (
        ciphertextHash: members.hash('ciphertextHash'),
        enc: members.maybe('enc', members.bytes) ?? (throw Refusal.form),
        head: Head._read(members),
      ),
    );
    if (head.account != account || head.to != self) throw Refusal.recipient;
    final from = list.reachable(head.from);
    if (from == null) throw Refusal.sender;
    final own = list.device(self);
    if (own == null) throw Refusal.recipient;
    if (!from.role.hosts && !own.role.hosts) throw Refusal.role;
    if (!Signed(
      envelope.head,
      envelope.signature,
    ).isBy(from.identityKey, Purpose.envelope)) {
      throw Refusal.signature;
    }
    if (!list.has(head.list)) throw Refusal.listUnknown;
    if (aeadOf(head.suite) == null || !own.suites.contains(head.suite)) {
      throw Refusal.suite;
    }
    return (
      head: head,
      enc: enc,
      ciphertextHash: ciphertextHash,
      from: from,
      self: own,
    );
  }
}

/// The time to write into the next envelope to a recipient, where [last]
/// is that of the one before. `again` says that the clock had been wrong:
/// every kept envelope that was not taken, and the last erase, are then
/// sealed anew.
({int at, bool again}) nextAt(int last, int now) {
  if (last > now + clockTolerance.inMilliseconds) return (at: now, again: true);
  return (at: last >= now ? last + 1 : now, again: false);
}
