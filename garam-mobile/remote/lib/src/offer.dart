/// What the two devices of an approval give each other. None of it says
/// yet that a person checked anything: approval.dart puts it in order.
library;

import 'dart:typed_data';

import 'boringssl.dart';
import 'codec.dart';
import 'device.dart';
import 'document.dart';
import 'keys.dart';
import 'refusal.dart';

/// How the two devices of an approval check each other.
enum Way { qr, numbers }

/// Where a list stood as an offer was made.
typedef ListPlace = ({Hash hash, Hash id, int sequence});

/// What a device says of itself in an approval. [adds] and [list] are the
/// listed device's alone.
final class Offer {
  Offer._read(Members members)
    : account = members.text('account'),
      adds = switch (members.maybe('adds', members.text)) {
        final adds? => Kind(adds),
        null => null,
      },
      approval = members.randomId('approval'),
      device = Device.of(members.value('device')),
      list = members.maybe(
        'list',
        (name) => Members.all(
          members.value(name),
          (list) => (
            hash: list.hash('hash'),
            id: list.hash('id'),
            sequence: list.integer('sequence'),
          ),
        ),
      ),
      way = members.text('way') {
    members
      ..integer('at')
      ..hash('random')
      ..version();
  }

  final String account;
  final Kind? adds;
  final RandomId approval;
  final Device device;
  final ListPlace? list;
  final String way;

  /// Draws the offer's random value and signs it with the identity key of
  /// its device.
  static Future<Signed> sign(
    Reading of, {
    required int at,
    required Device device,
    required SigningKey identity,
    Kind? adds,
    ListPlace? list,
  }) => Signed.sign(Purpose.offer, {
    'account': of.account,
    'adds': ?adds?.name,
    'approval': of.id.text,
    'at': at,
    'device': device.json,
    if (list != null)
      'list': {
        'hash': list.hash.text,
        'id': list.id.text,
        'sequence': list.sequence,
      },
    'random': Hash.random().text,
    'v': version,
    'way': of.way.name,
  }, identity);
}

/// What an offer has to be of.
final class Reading {
  Reading(this.account, this.id, this.way);

  final String account;
  final RandomId id;
  final Way way;

  /// Reads the new device's offer on the listed one, where the person
  /// chose to add the kind [adds].
  Offer ofNew(Signed given, Kind adds) {
    final offer = _of(given);
    if (offer.adds != null || offer.list != null) throw Refusal.offer;
    if (offer.device.kind != adds) throw Refusal.kind;
    return offer;
  }

  /// Reads the listed device's offer on the new one, which is of the kind
  /// [own].
  Offer ofListed(Signed given, Kind own) {
    final offer = _of(given);
    if (offer.adds == null ||
        offer.list == null ||
        offer.device.kind == Kind.browser) {
      throw Refusal.offer;
    }
    if (offer.adds != own) throw Refusal.kind;
    return offer;
  }

  Offer _of(Signed given) {
    final offer = decode(given.document, Offer._read);
    if (offer.account != account ||
        offer.approval != id ||
        offer.way != way.name ||
        !given.isBy(offer.device.identityKey, Purpose.offer)) {
      throw Refusal.offer;
    }
    offer.device.check(account);
    return offer;
  }
}

/// The hash the new device gives before its offer.
Hash commitmentTo(Signed offer) => Purpose.commitment.hash([offer.document]);

/// Refuses an offer other than the one committed to.
void checkCommitment(Hash commitment, Signed offer) {
  if (!sameSecret(commitmentTo(offer).bytes, commitment.bytes)) {
    throw Refusal.commit;
  }
}

/// The two numbers of six digits. The new device shows the first one, and
/// the listed one the second once the first was typed right.
({String first, String second}) numbersOf(Signed ofNew, Signed ofListed) {
  final hash = Purpose.numbers.hash([
    Purpose.offer.hash([ofNew.document]).bytes,
    Purpose.offer.hash([ofListed.document]).bytes,
  ]).bytes;
  String digits(int from) {
    // The eight bytes as one number, which a Dart integer has no room for.
    var rest = 0;
    for (final byte in hash.skip(from).take(8)) {
      rest = (rest * 256 + byte) % 1000000;
    }
    return '$rest'.padLeft(6, '0');
  }

  return (first: digits(0), second: digits(8));
}

/// What the showing device's code holds.
final class QrCode {
  QrCode._(this.byNew, this.approval, this._secret, this._offer);

  /// Draws the secret of a code for [offer].
  QrCode.of(RandomId approval, Signed offer, {required bool byNew})
    : this._(
        byNew,
        approval,
        randomBytes(32),
        Purpose.offer.hash([offer.document]),
      );

  /// Reads a scanned code. [byNew] is the side that shows it, which is the
  /// other one than the scanning device's.
  factory QrCode.read(String text, {required bool byNew}) {
    if (!text.startsWith(_prefix)) throw Refusal.code;
    final Uint8List bytes;
    try {
      bytes = fromBase64(text.substring(_prefix.length));
    } on Refusal {
      throw Refusal.code;
    }
    if (bytes.length != 81 || bytes.first != (byNew ? 1 : 2)) {
      throw Refusal.code;
    }
    return QrCode._(
      byNew,
      RandomId.of(bytes.sublist(1, 17)),
      bytes.sublist(17, 49),
      Hash.of(bytes.sublist(49)),
    );
  }

  static const _prefix = 'RD1.';

  /// Whether the new device shows it.
  final bool byNew;
  final RandomId approval;

  /// It never reaches garam.
  final Uint8List _secret;

  /// The hash of the shown device's offer.
  final Hash _offer;

  /// What the code is drawn from.
  String get text =>
      _prefix +
      toBase64(
        Uint8List.fromList([
          byNew ? 1 : 2,
          ...approval.bytes,
          ..._secret,
          ..._offer.bytes,
        ]),
      );

  /// Refuses an offer other than the one the code is of.
  void checkOffer(Signed shown) {
    if (Purpose.offer.hash([shown.document]) != _offer) throw Refusal.offer;
  }

  /// What the scanning device gives beside its own offer.
  Hash prove(Signed scanning) => Hash.of(
    hmacSha256(
      _secret,
      Purpose.qrCode.input([
        _offer.bytes,
        Purpose.offer.hash([scanning.document]).bytes,
      ]),
    ),
  );

  /// Refuses a proof that was not made with the code's secret for that
  /// offer.
  void checkProof(Signed scanning, Hash proof) {
    if (!sameSecret(prove(scanning).bytes, proof.bytes)) throw Refusal.proof;
  }
}
