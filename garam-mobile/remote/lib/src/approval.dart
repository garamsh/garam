/// An approval is a row of steps. Each has a type of its own that only
/// the step before it gives, so none can be left out or taken before its
/// time, and what a device said of itself comes out only at the end, as a
/// [Newcomer] or a [Sponsor]. A step is taken once, whatever becomes of
/// it: with any refusal the approval is over.
///
/// By numbers, the listed device goes [AsListed.beginNumbers],
/// [ListedNumbers.commitment], [ListedCommitted.offer],
/// [ListedTyping.typed], and the new one [AsNew.beginNumbers],
/// [NewNumbers.offer], [NewTyping.typed]. By code, the showing one goes
/// `showCode`, `offer`, and the scanning one [AsListed.beginScan] (where
/// it is the listed one), `scan`, `offer`.
///
/// Every step takes the [Moment] at which it is taken.
library;

import 'dart:convert';

import 'boringssl.dart' show sameSecret;
import 'codec.dart';
import 'device.dart';
import 'device_list.dart';
import 'document.dart';
import 'keys.dart';
import 'offer.dart';
import 'refusal.dart';

/// How long an approval is open, by [Moment.running] of each device.
const approvalLasts = Duration(minutes: 2);

/// This device's two clocks, which the app reads anew for each step.
final class Moment {
  const Moment({required this.wall, required this.running});

  /// The time of day in milliseconds since 1970, which a person can set. An
  /// offer names it, and [Tries] counts its hour by it across restarts.
  final int wall;

  /// How long the device has been on, its sleep counted, which nobody can
  /// set: `SystemClock.elapsedRealtime` on Android, `mach_continuous_time`
  /// on an iPhone. The time of an approval is measured by it alone. Dart's
  /// [Stopwatch] does not serve, since it can stop while a phone sleeps.
  final Duration running;
}

/// What the steps of one approval on one device share.
final class _Approval {
  _Approval(this.reading, this._began);

  final Reading reading;
  final Duration _began;

  /// How many steps were taken.
  int _taken = 0;

  bool isOpen(Moment now) =>
      now.running >= _began && now.running - _began < approvalLasts;

  /// Takes the step [at], which is given once and in time.
  void step(int at, Moment now) {
    if (_taken != at || !isOpen(now)) throw Refusal.ended;
    _taken++;
  }
}

/// A new device that was checked on the listed one. Once the person
/// confirmed it, [DeviceList.signAdd] adds it.
final class Newcomer {
  Newcomer._(this._approval, this.device, this.by);

  final _Approval _approval;

  /// The new device, for the person to confirm.
  final Device device;

  /// The listed device that took part.
  final Hash by;

  bool isOpen(Moment now) => _approval.isOpen(now);
}

/// The listed device that was checked on the new one. Once the person
/// confirmed it, [DeviceList.joined] checks the list by it.
final class Sponsor {
  /// The steps alone make one: an app has no [Offer].
  Sponsor.of(this.own, Offer offer) : device = offer.device, list = offer.list!;

  /// The new device itself.
  final Device own;

  /// The listed device, for the person to confirm.
  final Device device;

  /// Where its list stood.
  final ListPlace list;
}

/// What the code [text] and its offer [shown] prove of the listed device
/// that shows it, to a new device of the kind [own] before it has keys of
/// its own. It takes no step: [NewScanned.offer] checks the offer again.
({RandomId approval, Device device, ListPlace list}) shownBy(
  String text,
  Signed shown, {
  required String account,
  required Kind own,
}) {
  final code = QrCode.read(text, byNew: false)..checkOffer(shown);
  final offer = Reading(account, code.approval, Way.qr).ofListed(shown, own);
  return (approval: code.approval, device: offer.device, list: offer.list!);
}

/// Whether [text] has the form of a code that the new device shows, with
/// [byNew], or that the listed one does.
bool isCode(String text, {required bool byNew}) {
  try {
    QrCode.read(text, byNew: byNew);
    return true;
  } on Refusal {
    return false;
  }
}

/// A device that is to be approved.
final class AsNew {
  AsNew({required this.account, required this.device, required this.identity});

  final String account;
  final Device device;
  final SigningKey identity;

  _Approval _begin(RandomId id, Way way, Moment now) =>
      _Approval(Reading(account, id, way), now.running);

  Future<Signed> _offer(_Approval approval, Moment now) => Offer.sign(
    approval.reading,
    at: now.wall,
    device: device,
    identity: identity,
  );

  Sponsor _sponsor(_Approval approval, Signed given) =>
      Sponsor.of(device, approval.reading.ofListed(given, device.kind));

  /// Begins the approval [id] by two numbers. The commitment alone is
  /// given to garam.
  Future<({Hash commitment, NewNumbers next})> beginNumbers(
    RandomId id,
    Moment now,
    Tries tries,
  ) async {
    if (!tries.isOpen(now.wall)) throw Refusal.tries;
    final approval = _begin(id, Way.numbers, now);
    final own = await _offer(approval, now);
    return (
      commitment: commitmentTo(own),
      next: NewNumbers._(approval, this, own),
    );
  }

  /// Begins the approval [id] by a code. The offer is given to garam.
  Future<({Signed own, NewShowing next})> showCode(
    RandomId id,
    Moment now,
  ) async {
    final approval = _begin(id, Way.qr, now);
    final own = await _offer(approval, now);
    return (
      own: own,
      next: NewShowing._(approval, QrCode.of(id, own, byNew: true), this),
    );
  }

  /// Begins the approval that a scanned code names.
  NewScanned scan(String text, Moment now) {
    final code = QrCode.read(text, byNew: false);
    return NewScanned._(_begin(code.approval, Way.qr, now), this, code);
  }
}

/// A listed device that approves another.
final class AsListed {
  AsListed({
    required this.list,
    required this.device,
    required this.identity,
    required this.adds,
  });

  final DeviceList list;

  /// The device as its entry has it. Its key document may be a newer one.
  final Device device;
  final SigningKey identity;

  /// The kind of device the person chose to add.
  final Kind adds;

  _Approval _begin(Way way, Moment now) =>
      _Approval(Reading(list.account, RandomId.random(), way), now.running);

  Future<Signed> _offer(_Approval approval, Moment now) => Offer.sign(
    approval.reading,
    at: now.wall,
    device: device,
    identity: identity,
    adds: adds,
    list: (hash: list.newest, id: list.id, sequence: list.sequence),
  );

  Newcomer _newcomer(_Approval approval, Signed given) => Newcomer._(
    approval,
    approval.reading.ofNew(given, adds).device,
    device.id,
  );

  /// Begins an approval by two numbers.
  ListedNumbers beginNumbers(Moment now, Tries tries) {
    if (!tries.isOpen(now.wall)) throw Refusal.tries;
    return ListedNumbers._(_begin(Way.numbers, now), this);
  }

  /// Begins an approval by a code. The offer is given to garam.
  Future<({Signed own, ListedShowing next})> showCode(Moment now) async {
    final approval = _begin(Way.qr, now);
    final own = await _offer(approval, now);
    final code = QrCode.of(approval.reading.id, own, byNew: false);
    return (own: own, next: ListedShowing._(approval, code, this));
  }

  /// Begins an approval in which this device scans. The new one is told
  /// its ID through garam and shows the code.
  ListedScan beginScan(Moment now) => ListedScan._(_begin(Way.qr, now), this);
}

/// A step of an approval.
sealed class _Step {
  _Step(this._approval);

  final _Approval _approval;

  /// The ID that the listed device drew.
  RandomId get approvalId => _approval.reading.id;
}

/// Waits on the listed device for the new one's commitment.
final class ListedNumbers extends _Step {
  ListedNumbers._(super.approval, this._as);

  final AsListed _as;

  /// Takes the new device's commitment, and only then makes the listed
  /// device's offer, to be given to garam.
  Future<({Signed own, ListedCommitted next})> commitment(
    Hash commitment,
    Moment now,
  ) async {
    _approval.step(0, now);
    final own = await _as._offer(_approval, now);
    return (own: own, next: ListedCommitted._(_approval, _as, commitment, own));
  }
}

/// Waits on the listed device for the new one's offer.
final class ListedCommitted extends _Step {
  ListedCommitted._(super.approval, this._as, this._commitment, this._own);

  final AsListed _as;
  final Hash _commitment;
  final Signed _own;

  /// Takes the new device's offer, which has to be the one that was
  /// committed to.
  ListedTyping offer(Signed given, Moment now) {
    _approval.step(1, now);
    checkCommitment(_commitment, given);
    final newcomer = _as._newcomer(_approval, given);
    final numbers = numbersOf(given, _own);
    return ListedTyping._(_approval, numbers.first, numbers.second, newcomer);
  }
}

/// A device that waits for a person to type the number the other one
/// shows.
sealed class _Typing extends _Step {
  _Typing(super.approval, this._right);

  final String _right;

  void _typed(int step, String number, Moment now, Tries tries) {
    if (!tries.isOpen(now.wall)) throw Refusal.tries;
    _approval.step(step, now);
    checkNumber(_right, number, now.wall, tries);
  }
}

/// Refuses another number than [right], and notes it in [tries].
void checkNumber(String right, String number, int now, Tries tries) {
  if (sameSecret(utf8.encode(number), utf8.encode(right))) return;
  tries._add(now);
  throw Refusal.number;
}

/// Waits on the listed device for the first number.
final class ListedTyping extends _Typing {
  ListedTyping._(super.approval, super.right, this._second, this._newcomer);

  final String _second;
  final Newcomer _newcomer;

  /// Takes the number the person typed. Once it is right, `second` is what
  /// the listed device shows. [tries] is stored before the answer is
  /// shown, also where it is a refusal.
  ({String second, Newcomer newcomer}) typed(
    String number,
    Moment now,
    Tries tries,
  ) {
    _typed(2, number, now, tries);
    return (second: _second, newcomer: _newcomer);
  }
}

/// Waits on the new device for the listed one's offer.
final class NewNumbers extends _Step {
  NewNumbers._(super.approval, this._as, this._own);

  final AsNew _as;
  final Signed _own;

  /// Takes the listed device's offer. Only then `own`, the new device's,
  /// is given to garam, and `first` is shown.
  ({Signed own, String first, NewTyping next}) offer(Signed given, Moment now) {
    _approval.step(0, now);
    final sponsor = _as._sponsor(_approval, given);
    final numbers = numbersOf(_own, given);
    return (
      own: _own,
      first: numbers.first,
      next: NewTyping._(_approval, numbers.second, sponsor),
    );
  }
}

/// Waits on the new device for the second number.
final class NewTyping extends _Typing {
  NewTyping._(super.approval, super.right, this._sponsor);

  final Sponsor _sponsor;

  /// Takes the number the person typed. [tries] is stored before the
  /// answer is shown, also where it is a refusal.
  Sponsor typed(String number, Moment now, Tries tries) {
    _typed(1, number, now, tries);
    return _sponsor;
  }
}

/// A device that shows a code.
sealed class _Showing extends _Step {
  _Showing(super.approval, this._code);

  final QrCode _code;

  /// The text of the code. Its secret never goes to garam.
  String get code => _code.text;

  void _scanned(Signed scanning, Hash proof, Moment now) {
    _approval.step(0, now);
    _code.checkProof(scanning, proof);
  }
}

/// Waits on the listed device for the new one that scans.
final class ListedShowing extends _Showing {
  ListedShowing._(super.approval, super.code, this._as);

  final AsListed _as;

  /// Takes the offer of the device that scanned, and its proof.
  Newcomer offer(Signed scanning, Hash proof, Moment now) {
    _scanned(scanning, proof, now);
    return _as._newcomer(_approval, scanning);
  }
}

/// Waits on the new device for the listed one that scans.
final class NewShowing extends _Showing {
  NewShowing._(super.approval, super.code, this._as);

  final AsNew _as;

  /// Takes the offer of the device that scanned, and its proof.
  Sponsor offer(Signed scanning, Hash proof, Moment now) {
    _scanned(scanning, proof, now);
    return _as._sponsor(_approval, scanning);
  }
}

/// Waits on the listed device for the code of the new one.
final class ListedScan extends _Step {
  ListedScan._(super.approval, this._as);

  final AsListed _as;

  /// Takes the text of the code, which has to be of this approval.
  ListedScanned scan(String text, Moment now) {
    _approval.step(0, now);
    final code = QrCode.read(text, byNew: true);
    if (code.approval != approvalId) throw Refusal.code;
    return ListedScanned._(_approval, _as, code);
  }
}

/// Waits on the listed device for the new one's offer.
final class ListedScanned extends _Step {
  ListedScanned._(super.approval, this._as, this._code);

  final AsListed _as;
  final QrCode _code;

  /// Takes the offer of the device that shows the code. `own` and `proof`
  /// are given to garam.
  Future<({Signed own, Hash proof, Newcomer newcomer})> offer(
    Signed shown,
    Moment now,
  ) async {
    _approval.step(1, now);
    _code.checkOffer(shown);
    final newcomer = _as._newcomer(_approval, shown);
    final own = await _as._offer(_approval, now);
    return (own: own, proof: _code.prove(own), newcomer: newcomer);
  }
}

/// Waits on the new device for the listed one's offer.
final class NewScanned extends _Step {
  NewScanned._(super.approval, this._as, this._code);

  final AsNew _as;
  final QrCode _code;

  /// Takes the offer of the device that shows the code. `own` and `proof`
  /// are given to garam.
  Future<({Signed own, Hash proof, Sponsor sponsor})> offer(
    Signed shown,
    Moment now,
  ) async {
    _approval.step(0, now);
    _code.checkOffer(shown);
    final sponsor = _as._sponsor(_approval, shown);
    final own = await _as._offer(_approval, now);
    return (own: own, proof: _code.prove(own), sponsor: sponsor);
  }
}

/// The wrong numbers typed on a device. One is kept for a device across
/// its approvals and restarts.
final class Tries {
  Tries() : _wrong = [], _until = 0;

  /// Reads what [json] gave before.
  Tries.read(Json json)
    : _wrong = [...(json['wrong']! as List<Object?>).cast<int>()],
      _until = json['until']! as int;

  static const _hour = Duration.millisecondsPerHour;

  /// When each of the latest wrong ones was typed.
  final List<int> _wrong;

  /// When approvals by numbers are taken again.
  int _until;

  /// To be stored.
  Json get json => {
    'wrong': [..._wrong],
    'until': _until,
  };

  /// Whether an approval by numbers may begin, at [Moment.wall].
  bool isOpen(int now) => now >= _until;

  /// Notes a wrong number. The fifth within an hour ends approvals by
  /// numbers for an hour.
  void _add(int now) {
    _wrong
      ..removeWhere((at) => now - at >= _hour)
      ..add(now);
    if (_wrong.length >= 5) {
      _wrong.clear();
      _until = now + _hour;
    }
  }
}
