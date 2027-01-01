import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/inbox/garam_inbox.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_inbox.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import 'fake_api.dart';
import 'pumped_app.dart';

const _asked = '회사 자료를 준비해 달라고 했습니다';
const _downloaded = '회사 자료를 내려받았습니다';
const _button = '회사 자료';

Map<String, Object?> _served(String what) => {
  'id': what,
  'org': 'seum',
  'orgName': '세움',
  'at': '2027-01-01T05:00:00Z',
  'kind': 'company',
  'link': 'grn:seum/iam/org-export/e1',
  'of': {'type': 'company', 'id': 'e1', 'company': what},
  'turn': 'none',
  'preview': 'read',
  'title': '세움',
};

InboxRow _row(CompanyChange company, int minute) => InboxRow(
  id: company.name,
  link: 'grn:seum/iam/org-export/e1',
  at: DateTime(demoNow.year, demoNow.month, demoNow.day, 9, minute),
  what: InboxWhat.company,
  title: '세움',
  from: const InboxSender('grn:root/iam/user/jimin', '이지민'),
  org: 'seum',
  orgName: '세움',
  company: company,
);

Future<FakeSession> _open(WidgetTester tester, {required bool owner}) async {
  usePhone(tester);
  final session = FakeSession();
  final inbox = FakeInbox(
    InboxList(
      rows: [
        _row(CompanyChange.exportAsked, 1),
        _row(CompanyChange.exportDownloaded, 5),
      ],
    ),
  );
  if (owner) inbox.owned.add('seum');
  await tester.pumpWidget(
    GaramApp(
      host: FakeHost(),
      lock: FakeLock(on: false),
      session: session,
      cowork: FakeCowork(),
      inbox: inbox,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  // The working ring turns without end, so nothing settles.
  await tester.pump(const Duration(milliseconds: 300));
  await tester.scrollUntilVisible(find.text(_downloaded), 200);
  await tester.tap(find.text(_downloaded));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  return session;
}

void main() {
  test('a row says what was done with the data', () async {
    final api = FakeApi()
      ..answer('GET /v1/me/inbox', {
        'rows': [
          _served('export_asked'),
          _served('export_downloaded'),
          _served('export_failed'),
          _served('staff_read'),
        ],
        'yours': 0,
      });
    final list = await GaramInbox(api.call).watch().first;
    expect(
      [for (final row in list.rows) (row.what, row.company)],
      [
        (InboxWhat.company, CompanyChange.exportAsked),
        (InboxWhat.company, CompanyChange.exportDownloaded),
        (InboxWhat.company, CompanyChange.exportFailed),
        (InboxWhat.company, CompanyChange.other),
      ],
    );
  });

  test('an owner is told from everybody else, on any page', () async {
    final api = FakeApi()
      ..on['GET /v1/orgs'] = (uri, _) => (
        200,
        uri.queryParameters['pageToken'] == null
            ? {
                'organizations': [
                  {'grn': 'grn:root/iam/org/seum', 'role': 'admin'},
                ],
                'nextPageToken': '2',
              }
            : {
                'organizations': [
                  {'grn': 'grn:root/iam/org/hanbit', 'role': 'owner'},
                ],
              },
      );
    final inbox = GaramInbox(api.call);
    expect(await inbox.owns('hanbit'), true);
    expect(await inbox.owns('seum'), false);
    expect(await inbox.owns('mir'), false);
    expect(await GaramInbox(FakeApi().call).owns('seum'), false);
  });

  testWidgets('a line opens what was done, and an owner the data', (
    tester,
  ) async {
    final session = await _open(tester, owner: true);
    expect(find.text(_asked), findsOneWidget);
    expect(find.text('이지민 · 09:05'), findsOneWidget);
    await tester.tap(find.text(_button));
    await tester.pump();
    expect(session.asked.last, '$demoMarker open seum companyData');
  });

  testWidgets('an administrator is led to no data', (tester) async {
    await _open(tester, owner: false);
    expect(find.text(_asked), findsOneWidget);
    expect(find.text(_button), findsNothing);
  });
}
