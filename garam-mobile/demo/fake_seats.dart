/// Seats that wait, for the demo and the tests.
library;

import 'package:garam_mobile/seats/seats_port.dart';

class FakeSeats implements SeatsPort {
  FakeSeats({
    List<SeatWait>? waits,
    this.older = false,
    this.unreadRights = false,
  }) : waits = waits ?? [application];

  static final application = SeatWait(
    seat: 'grn:seoum/iam/seat/4k7q2m',
    org: 'seoum',
    orgName: '세움 개발팀',
    stand: SeatStand.application,
    name: '고객 응대',
    member: '지수',
    at: DateTime(2026, 7, 28, 13, 52),
  );

  final List<SeatWait> waits;
  bool older, unreadRights;

  /// What the next answer throws.
  SeatRefused? refuses;

  var given = const [
    SeatRight(id: 'r1', kind: SeatRightKind.team, name: '고객 지원', givable: true),
    SeatRight(
      id: 'r2',
      kind: SeatRightKind.page,
      name: '응대 말',
      role: 'view',
      givable: true,
    ),
    SeatRight(id: 'r3', kind: SeatRightKind.policy, name: '환불 승인'),
  ];

  /// What was answered, as a word, the seat and the rights.
  final answered = <(String, String, List<String>?)>[];

  @override
  Future<SeatWaits> waiting(Map<String, String> orgs) async =>
      SeatWaits([...waits]);

  @override
  Future<SeatTerms?> read(SeatWait wait) async => !waits.contains(wait)
      ? null
      : SeatTerms(
          wait: wait,
          job: '고객 문의에 답합니다',
          instructions: '문의를 읽고 답을 씁니다. 환불은 사람에게 넘깁니다.',
          version: 1,
          request: 'q1',
        );

  @override
  Future<List<SeatRight>?> rights(SeatTerms terms) async {
    if (unreadRights) throw const SeatsUnread();
    return older ? null : given;
  }

  @override
  Future<void> approve(SeatTerms terms, List<String>? rights) async =>
      _take('approve', terms, rights);

  @override
  Future<void> decline(SeatTerms terms) async => _take('decline', terms, null);

  void _take(String word, SeatTerms terms, List<String>? rights) {
    if (refuses case final refused?) {
      refuses = null;
      throw refused;
    }
    answered.add((word, terms.wait.seat, rights));
    waits.remove(terms.wait);
  }
}
