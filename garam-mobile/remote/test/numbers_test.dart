import 'dart:convert';

import 'package:garam_remote/garam_remote.dart';
import 'package:test/test.dart';

import 'cast.dart';

void main() {
  final cases = casesOf(vectors<Object>('numbers.json'));
  for (final one in cases) {
    test(one['name'], () async {
      var marks = const Marks();
      final rows = <int, Row>{};
      for (final step in casesOf(one['steps'])) {
        final why = jsonEncode(step);
        // Read from what was stored alone, as after a restart.
        final numbers = Numbers(marks, rows.values);
        Change? change;
        Refusal? refused;
        final now = step['now']! as int;
        final number = step['number'] as int? ?? 0;
        final until = step['until'] as int? ?? 0;
        final oldest = step['oldest'] as int? ?? 0;
        List<Row>? put = const [];
        if (step['ended'] == true) {
          put = numbers.end(number, until);
        } else if (number > 0) {
          final id = switch (step['id']) {
            null => null,
            final id => RandomId.read(id),
          };
          try {
            (:put, :refused) = numbers.take(number, until, id);
          } on Refusal catch (refusal) {
            (put, refused) = (null, refusal);
          }
        }
        if (put != null) {
          change = numbers.settle(marks, put, oldest: oldest, now: now);
        }
        final reason = step['again'] == true ? 'again' : step['refused'];
        expect(refused?.reason, reason, reason: why);
        expect(
          put == null,
          reason == 'ended' || reason == 'number_used',
          reason: 'whether nothing changes: $why',
        );

        if (change != null) {
          numbers.apply(change);
          marks = Marks.read(_stored(change.marks.json));
          for (final row in change.put) {
            rows[row.number] = Row.read(_stored(row.json));
          }
          change.forget.forEach(rows.remove);
        }
        final kept = [
          for (final row in rows.values)
            if (!row.ended) row.number,
        ];
        expect(kept, unorderedEquals(_integers(step['kept'])), reason: why);
        expect(marks.through, step['received'], reason: why);
        expect(numbers.missing(200), _integers(step['missing']), reason: why);
      }
    });
  }

  test('what changed is written alone', () {
    final numbers = Numbers();
    for (var number = 1; number <= 100; number++) {
      final taken = numbers.take(number, now + 7 * day, RandomId.random());
      final change = numbers.settle(
        numbers.marks,
        taken.put,
        oldest: 1,
        now: now,
      );
      expect(change.put, hasLength(1));
      expect(change.forget, isEmpty);
      numbers.apply(change);
    }
    final far = numbers.take(1000000, now + 7 * day, RandomId.random());
    numbers.apply(numbers.settle(numbers.marks, far.put, oldest: 1, now: now));
    expect(numbers.missing(3), [101, 102, 103]);
  });

  test('a change is applied once, to what it was made of', () {
    final numbers = Numbers();
    Change of(Numbers numbers, int number) => numbers.settle(
      numbers.marks,
      numbers.take(number, now + 7 * day, RandomId.random()).put,
      oldest: 1,
      now: now,
    );
    numbers.apply(of(numbers, 9));
    // These two leave the marks as they are.
    final five = of(numbers, 5), six = of(numbers, 6);
    expect(five.marks.json, numbers.marks.json);
    numbers.apply(six);
    for (final late in [five, six, of(Numbers(), 1)]) {
      expect(() => numbers.apply(late), throwsStateError);
    }
    expect(numbers.missing(9), [1, 2, 3, 4, 5, 7, 8]);
    numbers.apply(of(numbers, 5));
    expect(numbers.missing(9), [1, 2, 3, 4, 7, 8]);
  });
}

Json _stored(Json json) => jsonDecode(jsonEncode(json)) as Json;

List<int> _integers(Object? list) => (list! as List<Object?>).cast<int>();
