import 'approval.dart' show Moment, Newcomer, Sponsor;
import 'codec.dart';
import 'device.dart';
import 'document.dart';
import 'keys.dart';
import 'refusal.dart';

/// How many devices a list has at once.
const maxDevices = 32;

/// One entry of the list, which adds or removes one device.
final class _Entry {
  _Entry._read(Members members)
    : account = members.text('account'),
      device = members.value('device'),
      op = members.text('op'),
      previous = members.maybe('previous', members.hash),
      sequence = members.integer('sequence'),
      signer = members.hash('signer') {
    members
      ..integer('at')
      ..version();
  }

  static _Entry of(Signed entry) => decode(entry.document, _Entry._read);

  final String account;

  /// The device that is added, or the ID of the one that is removed.
  final Object device;
  final String op;
  final Hash? previous;
  final int sequence;
  final Hash signer;
}

/// The signed list of an owner's devices, as far as it was taken.
final class DeviceList {
  DeviceList._(this.account);

  /// Begins a list whose first entry adds [device] and is signed by its
  /// approval key. [at] is the time in milliseconds, as everywhere here.
  static Future<DeviceList> begin(
    String account,
    int at,
    Device device,
    SigningKey approval,
  ) async {
    final list = DeviceList._(account);
    return list
      ..take(await list._sign('add', device.json, at, device.id, approval));
  }

  /// Takes [entries], the first one first, of the list of [account].
  factory DeviceList.read(String account, List<Signed> entries) {
    final list = DeviceList._(account);
    entries.forEach(list.take);
    if (list._entries.isEmpty) throw Refusal.first;
    return list;
  }

  final String account;
  final _entries = <Signed>[];
  final _hashes = <Hash>[];

  /// The listed devices, in the order they were added.
  final _listed = <Hash, Device>{};

  /// Every device that was ever added.
  final _known = <Hash>{};

  /// The hash of the first entry.
  Hash get id => _hashes.first;

  /// The hash of the last entry, and its sequence.
  Hash get newest => _hashes.last;
  int get sequence => _hashes.length;

  /// The entries as they were signed.
  List<Signed> get entries => List.unmodifiable(_entries);

  /// The hash of the entry at [place] of [entries].
  Hash hashOf(int place) => _hashes[place];

  /// The listed devices.
  List<Device> get devices => List.unmodifiable(_listed.values);

  Device? device(Hash id) => _listed[id];

  /// Whether this has the entry of that hash.
  bool has(Hash entry) => _hashes.contains(entry);

  /// Refuses a list that does not hold the last entry a device took
  /// before.
  void goesOnFrom(Hash last) {
    if (!has(last)) throw Refusal.older;
  }

  /// Makes the entry that adds the device an approval checked, signed by
  /// the approval key of the device that took part in it. It is not part
  /// of this list until [take] takes it. Where garam took another entry
  /// first, the person is asked again and it is signed anew, within the
  /// time of the approval.
  Future<Signed> signAdd(Newcomer newcomer, Moment now, SigningKey approval) {
    if (!newcomer.isOpen(now)) throw Refusal.ended;
    return _sign('add', newcomer.device.json, now.wall, newcomer.by, approval);
  }

  /// Makes the entry that removes the device [id].
  Future<Signed> signRemove(
    Hash id,
    int at,
    Hash signer,
    SigningKey approval,
  ) => _sign('remove', id.text, at, signer, approval);

  Future<Signed> _sign(
    String op,
    Object device,
    int at,
    Hash signer,
    SigningKey approval,
  ) => Signed.sign(Purpose.listEntry, {
    'account': account,
    'at': at,
    'device': device,
    'op': op,
    if (_hashes.isNotEmpty) 'previous': newest.text,
    'sequence': sequence + 1,
    'signer': signer.text,
    'v': version,
  }, approval);

  /// Adds a signed entry. One that is refused changes nothing.
  /// [Refusal.fork] says that the entry would have held in the place of
  /// one that is here, which only garam or a copied key can bring about,
  /// since garam gives out entries of one chain.
  void take(Signed entry) {
    try {
      _append(entry);
    } on Refusal catch (refusal) {
      if (refusal == Refusal.previous && _forks(entry)) throw Refusal.fork;
      rethrow;
    }
  }

  void _append(Signed signed) {
    final entry = _Entry.of(signed);
    if (entry.account != account || !validAccount(account)) {
      throw Refusal.account;
    }
    final added = _entries.isEmpty
        ? _checkFirst(signed, entry)
        : _check(signed, entry);
    if (added != null) {
      _listed[added.id] = added;
      _known.add(added.id);
    } else {
      final id = Hash.read(entry.device);
      _listed.remove(id);
    }
    _entries.add(signed);
    _hashes.add(Purpose.listEntry.hash([signed.document]));
  }

  /// Answers the device that the entry adds, or null for one it removes.
  Device? _check(Signed signed, _Entry entry) {
    if (entry.previous != newest || entry.sequence != sequence + 1) {
      throw Refusal.previous;
    }
    final signer = _listed[entry.signer];
    if (signer == null) throw Refusal.signer;
    if (!signed.isBy(signer.approvalKey!.key, Purpose.listEntry)) {
      throw Refusal.signature;
    }
    switch (entry.op) {
      case 'add':
        final device = Device.of(entry.device)..check(account);
        if (_known.contains(device.id)) throw Refusal.deviceKnown;
        if (_listed.length >= maxDevices) throw Refusal.tooMany;
        return device;
      case 'remove':
        if (!_listed.containsKey(Hash.read(entry.device))) {
          throw Refusal.deviceUnknown;
        }
        return null;
    }
    throw Refusal.form;
  }

  Device _checkFirst(Signed signed, _Entry entry) {
    if (entry.sequence != 1 || entry.previous != null || entry.op != 'add') {
      throw Refusal.first;
    }
    final device = Device.of(entry.device)..check(account);
    if (entry.signer != device.id) throw Refusal.first;
    if (!signed.isBy(device.approvalKey!.key, Purpose.listEntry)) {
      throw Refusal.signature;
    }
    return device;
  }

  /// Whether an entry that does not go on from the last one would have
  /// been taken in another's place.
  bool _forks(Signed signed) {
    if (has(Purpose.listEntry.hash([signed.document]))) return false;
    final previous = _Entry.of(signed).previous;
    final at = previous == null ? -1 : _hashes.indexOf(previous);
    final then = DeviceList._(account);
    try {
      _entries.take(at + 1).forEach(then._append);
      then._append(signed);
    } on Refusal {
      return false;
    }
    return true;
  }

  /// Refuses a list other than the one of the approval: it goes on from
  /// the place the listed device's offer names, and adds the new device,
  /// as its own offer has it, by that device's signature.
  void joined(Sponsor sponsor) {
    final at = _hashes.indexOf(sponsor.list.hash);
    if (at < 0 || id != sponsor.list.id || at + 1 != sponsor.list.sequence) {
      throw Refusal.approvalList;
    }
    final own = encode(sponsor.own.json);
    final by = sponsor.device;
    for (final signed in _entries.skip(at + 1)) {
      final entry = _Entry.of(signed);
      if (entry.op != 'add' || !sameBytes(encode(entry.device), own)) continue;
      // One that was removed since has no key here.
      final key = _listed[by.id]?.approvalKey;
      if (entry.signer != by.id ||
          key == null ||
          !_same(key.json, by.approvalKey?.json)) {
        throw Refusal.approvalList;
      }
      return;
    }
    throw Refusal.approvalList;
  }

  static bool _same(Json a, Json? b) =>
      b != null && sameBytes(encode(a), encode(b));
}

/// Says that the session of that name at garam is [device]'s.
Future<Signed> signClaim({
  required String account,
  required int at,
  required Hash device,
  required String session,
  required SigningKey identity,
}) => Signed.sign(Purpose.session, {
  'account': account,
  'at': at,
  'device': device.text,
  'session': session,
  'v': version,
}, identity);
