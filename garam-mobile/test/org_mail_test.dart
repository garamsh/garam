import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/inbox/garam_inbox.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/inbox/mail_marks.dart';
import 'package:garam_mobile/inbox/mail_screen.dart';
import 'package:garam_mobile/cards/card_screen.dart';
import 'package:shared_preferences_platform_interface/in_memory_shared_preferences_async.dart';
import 'package:shared_preferences_platform_interface/shared_preferences_async_platform_interface.dart';

import '../demo/fake_cards.dart';
import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_inbox.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import 'fake_api.dart';
import 'pumped_app.dart';

const _inbox = 'GET /v1/me/inbox';
const _mails = 'GET /v1/me/org-mail';

Map<String, Object?> _mail(String id, String at, {String org = 'seum'}) => {
  'id': id,
  'org': org,
  'orgName': org == 'seum' ? '세움' : '한빛',
  'sender': 'g',
  'senderName': '이지민',
  'subject': '제목 $id',
  'body': '본문 $id',
  'sentAt': at,
};

Map<String, Object?> _read(String org, String state) => {
  'org': org,
  'name': org,
  'state': state,
};

Map<String, Object?> _row(String id, String at) => {
  'id': id,
  'org': 'seum',
  'at': at,
  'kind': 'task',
  'link': 'grn:seum/iam/task/$id',
  'of': {'type': 'move', 'move': 'assign'},
  'turn': 'none',
  'preview': 'read',
  'title': id,
};

FakeApi _api(
  List<Map<String, Object?>> mail, {
  List<Map<String, Object?>> rows = const [],
  String? next,
}) => FakeApi()
  ..answer(_inbox, {'rows': rows, 'yours': 0, 'nextPageToken': ?next})
  ..answer(_mails, {'mail': mail})
  ..answer('POST /v1/me/inbox', {});

GaramInbox _garam(FakeApi api) =>
    GaramInbox(api.call, now: () => DateTime(2027, 1, 1, 12));

Future<InboxList> _first(GaramInbox inbox, {String? org}) =>
    inbox.watch(org: org).first;

void main() {
  setUp(() {
    SharedPreferencesAsyncPlatform.instance =
        InMemorySharedPreferencesAsync.empty();
  });

  test('mail of the last year is a row that waits for nobody', () async {
    final list = await _first(
      _garam(
        _api([
          _mail('a', '2026-12-31T01:00:00Z'),
          _mail('old', '2025-12-01T01:00:00Z'),
        ]),
      ),
    );
    final row = list.rows.single;
    expect((row.what, row.turn, row.read), (InboxWhat.mail, false, false));
    expect((row.title, row.orgName, row.from?.name), ('제목 a', '세움', '이지민'));
    expect((row.mail?.body, list.mailUnread), ('본문 a', false));
  });

  test('at most five pages are read', () async {
    final api = _api([])
      ..answer(_mails, {'mail': <Object>[], 'nextPageToken': 'more'});
    await _first(_garam(api));
    expect(api.asksOf(_mails), hasLength(5));
  });

  test('only the organization looked at is listed', () async {
    final api = _api([
      _mail('a', '2026-12-31T01:00:00Z'),
      _mail('b', '2026-12-31T01:00:00Z', org: 'hanbit'),
    ]);
    final list = await _first(_garam(api), org: 'hanbit');
    expect([for (final row in list.rows) row.title], ['제목 b']);
    expect(api.asksOf(_mails).single.queryParameters['org'], 'hanbit');
  });

  test('mail older than the rows read waits for their page', () async {
    final list = await _first(
      _garam(
        _api(
          [
            _mail('new', '2026-12-31T01:00:00Z'),
            _mail('before', '2026-11-01T01:00:00Z'),
          ],
          rows: [_row('t', '2026-12-01T01:00:00Z')],
          next: '2',
        ),
      ),
    );
    expect([for (final row in list.rows) row.title], ['t', '제목 new']);
  });

  test('an organization left unread is said beside the mail read', () async {
    for (final (more, unread) in [
      (
        {
          'orgs': [_read('seum', 'read')],
          'outsideOrgs': 'read',
        },
        false,
      ),
      (
        {
          'orgs': [_read('seum', 'read'), _read('hanbit', 'slow')],
        },
        true,
      ),
      (
        {
          'orgs': [_read('hanbit', 'unavailable')],
        },
        true,
      ),
      ({'outsideOrgs': 'slow'}, true),
    ]) {
      final api = _api([])
        ..answer(_mails, {
          'mail': [_mail('a', '2026-12-31T01:00:00Z')],
          ...more,
        });
      final list = await _first(_garam(api));
      expect((list.rows.single.title, list.mailUnread), ('제목 a', unread));
    }
  });

  test('mail that cannot be read leaves the rest', () async {
    final api = _api([], rows: [_row('t', '2026-12-01T01:00:00Z')])
      ..answer(_mails, {'reason': 'down'}, 503);
    final list = await _first(_garam(api));
    expect((list.rows.single.title, list.mailUnread), ('t', true));
  });

  test('a garam without the list has no mail, and says nothing', () async {
    final api = _api([])..answer(_mails, {}, 404);
    expect((await _first(_garam(api))).mailUnread, false);
  });

  test('marks of mail stay on the phone, and garam is not sent them', () async {
    final api = _api([
      _mail('a', '2026-12-31T01:00:00Z'),
      _mail('b', '2026-12-31T02:00:00Z'),
    ]);
    final inbox = _garam(api);
    final ids = [for (final row in (await _first(inbox)).rows) row.id];
    final later = DateTime(2027, 1, 2, 9);
    await inbox.markRead(ids);
    await inbox.putOff([ids.first], later);
    await inbox.finish([ids.last]);
    expect(api.asksOf('POST /v1/me/inbox'), isEmpty);
    var rows = (await _first(_garam(api))).rows;
    expect(
      [for (final row in rows) (row.read, row.settled, row.later)],
      [(true, false, later), (true, true, null)],
    );
    await inbox.putOff([ids.first], null);
    await inbox.markUnread([ids.first]);
    rows = (await _first(_garam(api))).rows;
    expect((rows.first.read, rows.first.later), (false, null));

    await inbox.markRead([ids.first, 'kept']);
    expect(
      [
        for (final (method, _, body) in api.asked)
          if (method == 'POST') body,
      ],
      [
        {
          'ids': ['kept'],
          'read': true,
        },
      ],
    );
  });

  test('marks are gone once cleared', () async {
    const marks = MailMarks();
    await marks.mark(['x'], {'read': true});
    await marks.clear();
    expect(await marks.read(), isEmpty);
  });

  Future<void> open(WidgetTester tester, InboxRow row) async {
    usePhone(tester);
    await tester.pumpWidget(
      GaramApp(
        host: FakeHost(),
        lock: FakeLock(on: false),
        session: FakeSession(),
        cowork: FakeCowork(),
        cards: FakeCards(),
        inbox: FakeInbox(InboxList(rows: [row])),
        locale: const Locale('ko'),
        now: () => demoNow,
      ),
    );
    // The working ring turns without end, so nothing settles.
    await tester.pump(const Duration(milliseconds: 300));
    await tester.scrollUntilVisible(find.text(row.title), 200);
    await tester.tap(find.text(row.title));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
  }

  testWidgets('a mail\'s line says so and opens its words', (tester) async {
    await open(
      tester,
      InboxRow(
        id: 'pc:orgmail:a',
        link: 'pc:orgmail:a',
        at: demoNow,
        what: InboxWhat.mail,
        title: '연말 휴무 안내',
        from: const InboxSender('orgmail:seum', '이지민'),
        org: 'seum',
        orgName: '세움',
        mail: const OrgMail(subject: '연말 휴무 안내', body: '12월 31일부터 쉽니다.'),
      ),
    );
    expect(find.byType(MailScreen), findsOneWidget);
    expect(find.text('모든 구성원'), findsOneWidget);
    expect(find.text('12월 31일부터 쉽니다.'), findsOneWidget);
  });

  testWidgets('a card\'s line opens the card', (tester) async {
    await open(
      tester,
      InboxRow(
        id: 'r',
        link: 'grn:seum/iam/bot/kai#message=m',
        at: demoNow,
        what: InboxWhat.question,
        title: '배송 알림',
        from: const InboxSender('grn:seum/iam/bot/kai', '카이', bot: true),
        org: 'seum',
        orgName: '세움',
        card: 'c',
      ),
    );
    expect(find.byType(CardScreen), findsOneWidget);
    expect(find.text('늦어진 배송을 어떻게 알릴까요?'), findsOneWidget);
  });
}
