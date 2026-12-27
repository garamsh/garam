import 'dart:math';

import 'codec.dart';
import 'refusal.dart';

/// How far two clocks may be apart.
const clockTolerance = Duration(minutes: 5);

/// The numbers of one sender that only rise.
final class Marks {
  const Marks({
    this.through = 0,
    this.known = 0,
    this.live = 0,
    this.latest = 0,
    this.received = 0,
  });

  Marks.read(Json json)
    : through = json['through']! as int,
      known = json['known']! as int,
      live = json['live']! as int,
      latest = json['latest']! as int,
      received = json['received']! as int;

  /// The highest kept number up to which every one is used or has ended.
  /// This device's own words carry it as received.
  final int through;

  /// The highest kept number there is known to be.
  final int known;

  /// The highest numbers taken of those classes.
  final int live, latest;

  /// Up to which the other device has this one's kept words, which then
  /// need not be kept.
  final int received;

  Json get json => {
    'through': through,
    'known': known,
    'live': live,
    'latest': latest,
    'received': received,
  };

  Marks but({
    int? through,
    int? known,
    int? live,
    int? latest,
    int? received,
  }) => Marks(
    through: through ?? this.through,
    known: known ?? this.known,
    live: live ?? this.live,
    latest: latest ?? this.latest,
    received: received ?? this.received,
  );
}

/// One kept number that was used or has ended. The caller stores the
/// receipt it gave beside it, and finds that by the number and never by
/// the word's ID.
final class Row {
  const Row(this.number, {required this.until, this.id, this.ended = false});

  Row.read(Json json)
    : number = json['number']! as int,
      id = switch (json['id']) {
        null => null,
        final id => RandomId.read(id),
      },
      until = json['until']! as int,
      ended = json['ended']! as bool;

  final int number;

  /// The word's, null where none could be read.
  final RandomId? id;

  /// When the envelope ends, after which none of this number is opened any
  /// longer.
  final int until;

  /// Whether the number ended and no word came.
  final bool ended;

  Json get json => {
    'number': number,
    'id': id?.text,
    'until': until,
    'ended': ended,
  };
}

/// All that an envelope changes of the [Numbers] of its sender. It is
/// stored in one transaction with what the word did and the receipt, and
/// only then applied.
final class Change {
  Change._(
    this._of,
    this.marks, {
    required List<Row> put,
    required List<int> forget,
  }) : _revision = _of._revision,
       put = List.unmodifiable(put),
       forget = List.unmodifiable(forget);

  /// What it changes, as that stood when this was made.
  final Numbers _of;
  final int _revision;

  final Marks marks;

  /// Rows to write, over those with the same number.
  final List<Row> put;

  /// The numbers whose rows, with their receipts, are deleted.
  final List<int> forget;
}

/// What a device keeps of the numbers of one sender: the marks, and a row
/// for each kept number that was used. Both are stored, and each [Change]
/// says which of them to write. There is one object for a sender at a
/// time, since what takes from it stands in line at it.
final class Numbers {
  Numbers([this._marks = const Marks(), Iterable<Row> rows = const []])
    : _rows = {for (final row in rows) row.number: row};

  Marks _marks;
  final Map<int, Row> _rows;

  /// How many changes were applied.
  int _revision = 0;

  /// Done once nothing takes from this.
  Future<void> _free = Future.value();

  /// Runs [take] once all that came before it are done, well or not.
  Future<T> inLine<T>(Future<T> Function() take) {
    final taken = _free.then((_) => take());
    _free = taken.then<void>((_) {}, onError: (Object _) {});
    return taken;
  }

  Marks get marks => _marks;

  /// Makes this what was stored with [change], before the next envelope of
  /// the sender is opened. A change of what this no longer is would take a
  /// number back or use one twice, and throws a [StateError].
  void apply(Change change) {
    if (!identical(change._of, this) || change._revision != _revision) {
      throw StateError('the change was made of other numbers');
    }
    _revision++;
    _marks = change.marks;
    for (final row in change.put) {
      _rows[row.number] = row;
    }
    change.forget.forEach(_rows.remove);
  }

  /// The numbers to ask for again, at most [limit] of them, up to [last]
  /// where the relay names a higher one than is known.
  List<int> missing(int limit, {int last = 0}) {
    final missing = <int>[];
    for (
      var number = _marks.through + 1;
      number <= max(_marks.known, last) && missing.length < limit;
      number++
    ) {
      if (!_rows.containsKey(number)) missing.add(number);
    }
    return missing;
  }

  /// Takes the opened kept word [id] of a number. `refused` is
  /// [Refusal.again] where it was taken before, and [Refusal.idUsed] where
  /// the ID was used under another number; the number is then used all the
  /// same. Any other refusal is thrown, and nothing changes.
  ({List<Row> put, Refusal? refused}) take(
    int number,
    int until,
    RandomId? id,
  ) {
    final row = _rows[number];
    if (row == null) {
      if (number <= _marks.through) throw Refusal.ended;
      final again = id != null && _rows.values.any((other) => other.id == id);
      return (
        put: [Row(number, id: id, until: until)],
        refused: again ? Refusal.idUsed : null,
      );
    }
    if (row.ended) throw Refusal.ended;
    if (row.id != id) throw Refusal.numberUsed;
    return (
      put: [if (until > row.until) Row(number, id: id, until: until)],
      refused: Refusal.again,
    );
  }

  /// Notes that a number ended, unless it was used.
  List<Row> end(int number, int until) => [
    if (!_rows.containsKey(number) && number > _marks.through)
      Row(number, until: until, ended: true),
  ];

  /// The change of [marks] and [put], moved on by the rows there are then
  /// and by the oldest number the sender still keeps. Each row that no
  /// envelope can ask for any longer is forgotten.
  Change settle(
    Marks marks,
    List<Row> put, {
    required int oldest,
    required int now,
  }) {
    final rows = {..._rows, for (final row in put) row.number: row};
    var through = max(marks.through, oldest - 1);
    while (rows.containsKey(through + 1)) {
      through++;
    }
    final known = put.fold(
      max(marks.known, through),
      (known, row) => max(known, row.number),
    );
    bool over(Row row) =>
        row.number <= through && (row.ended || isPast(row.until, now));
    return Change._(
      this,
      marks.but(through: through, known: known),
      put: [
        for (final row in put)
          if (!over(row)) row,
      ],
      forget: [
        for (final number in _rows.keys)
          if (over(rows[number]!)) number,
      ]..sort(),
    );
  }
}

/// Whether an end is so far behind the clock [now] that an envelope with
/// it is refused.
bool isPast(int until, int now) => until < now - clockTolerance.inMilliseconds;
