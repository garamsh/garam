import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/seats/garam_seats.dart';
import 'package:garam_mobile/seats/seats_port.dart';

import 'fake_api.dart';

const _seat = 'grn:seoum/iam/seat/a1';

Map<String, Object?> _applied(String id, {String by = 'member'}) => {
  'id': 'grn:seoum/iam/seat/$id',
  'state': 'applied',
  'name': '응대',
  'job': '답하기',
  'instructions': '답합니다',
  'request': {
    'id': 'q-$id',
    'by': by,
    'member': {'id': 'grn:x', 'name': '지수'},
    'version': 3,
    'at': '2027-01-01T00:00:00Z',
  },
};

Map<String, Object?> _mine(
  String id,
  String state, {
  Map<String, Object?> more = const {},
}) => {
  'organization': {'id': 'grn:seoum', 'name': '세움'},
  'seat': 'grn:seoum/iam/seat/$id',
  'state': state,
  'terms': {
    'version': 2,
    'name': '정산',
    'job': '',
    'at': '2027-01-01T00:00:00Z',
  },
  ...more,
};

const _orgs = {'seoum': '세움'};

final _wait = SeatWait(
  seat: _seat,
  org: 'seoum',
  orgName: '세움',
  stand: SeatStand.application,
  name: '응대',
  at: DateTime(2027),
);

FakeApi _api() => FakeApi()
  ..answer('GET /v1/me/bot-seats', {'seats': <Object?>[]})
  ..answer('GET /v1/orgs/seoum/seats', {
    'seats': [_applied('a1')],
  })
  ..answer('GET /v1/orgs/seoum/seats/a1', _applied('a1'))
  ..answer('GET /v1/orgs/seoum/seats/a1/rights', {
    'rights': [
      {'id': 'r1', 'kind': 'team', 'givable': true},
      {'id': 'r2', 'kind': 'policy', 'givable': true},
    ],
  });

void main() {
  test('what waits: applications, requests and changed terms', () async {
    final api = _api()
      ..answer('GET /v1/me/bot-seats', {
        'seats': [
          _mine(
            'b1',
            'asked',
            more: {
              'request': {'id': 'q', 'by': 'organization'},
            },
          ),
          _mine(
            'b2',
            'filled',
            more: {
              'acceptedTerms': {'version': 1},
            },
          ),
          _mine(
            'b3',
            'filled',
            more: {
              'acceptedTerms': {'version': 1},
              'declinedVersion': 2,
            },
          ),
          _mine('a2', 'applied'),
        ],
      })
      ..answer('GET /v1/orgs/seoum/seats', {
        'seats': [_applied('a1'), _applied('a2')],
      });
    final read = await GaramSeats(api.call).waiting(_orgs);
    expect(read.list.map((wait) => (wait.seat.split('/').last, wait.stand)), [
      ('b1', SeatStand.request),
      ('b2', SeatStand.changed),
      // One's own application, a2, is not one to answer.
      ('a1', SeatStand.application),
    ]);
  });

  test('a 403 of an organization is no error, another failure is', () async {
    final api = _api()..answer('GET /v1/orgs/seoum/seats', {}, 403);
    var read = await GaramSeats(api.call).waiting(_orgs);
    expect(read.unread, isEmpty);
    api.answer('GET /v1/orgs/seoum/seats', {}, 503);
    read = await GaramSeats(api.call).waiting(_orgs);
    expect(read.unread, _orgs);
  });

  test('an approval names the version and the rights', () async {
    final api = _api()
      ..answer('POST /v1/orgs/seoum/seat-applications/q-a1/approval', {});
    final seats = GaramSeats(api.call);
    final terms = (await seats.read(_wait))!;
    final rights = (await seats.rights(terms))!;
    expect(rights.map((right) => right.givable), [true, false]);
    await seats.approve(terms, ['r1']);
    expect(api.asked.last.$3, {
      'version': 3,
      'rights': ['r1'],
    });
  });

  test("an older app's application is approved as it knows it", () async {
    final api = _api()
      ..answer('GET /v1/orgs/seoum/registered-bots/reg-a1', {
        'state': 'requested',
        'soulVersion': 3,
      })
      ..answer('POST /v1/orgs/seoum/registered-bots/reg-a1/approval', {});
    final seats = GaramSeats(api.call);
    final terms = (await seats.read(_wait))!;
    expect(await seats.rights(terms), isNull);
    await seats.approve(terms, null);
    expect(api.asked.last.$3, {'soulVersion': 3});
  });

  test('a changed seat is told from another refusal', () async {
    final api = _api()
      ..answer('POST /v1/orgs/seoum/seat-applications/q-a1/refusal', {
        'reason': 'bot_seat.changed',
      }, 409);
    final seats = GaramSeats(api.call);
    final terms = (await seats.read(_wait))!;
    await expectLater(
      seats.decline(terms),
      throwsA(isA<SeatRefused>().having((e) => e.changed, 'changed', true)),
    );
  });
}
