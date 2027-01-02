import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/lock_gate.dart';
import 'package:garam_mobile/cowork/cowork_port.dart';
import 'package:garam_mobile/cowork/garam_cowork.dart';
import 'package:garam_mobile/cowork/page_body.dart';
import 'package:garam_mobile/cowork/page_screen.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import 'pumped_app.dart';

Future<void> _pump(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 500));
}

const _org = CoworkOrg(slug: 'shop', name: '가게');

/// The demo Cowork, refusing when told to.
class _Port extends FakeCowork {
  _Port({this.body, this.empty = false});

  CoworkWhy? refusal;
  String? body;
  bool empty;
  var reads = 0;

  Future<T> _answer<T>(Future<T> Function() read) async {
    reads++;
    if (refusal case final why?) throw CoworkRefused(why);
    return read();
  }

  @override
  Future<CoworkRecent> recent(CoworkOrg org) => _answer(
    () async => empty ? const CoworkRecent([]) : await super.recent(org),
  );

  @override
  Future<CoworkPage> page(CoworkOrg org, String id) => _answer(() async {
    final page = await super.page(org, id);
    return CoworkPage(entry: page.entry, body: body ?? page.body);
  });
}

final _row = find.text('12월 28일 주간 회의', skipOffstage: false);
final _words = find.textContaining('1월 둘째 주', skipOffstage: false);

Future<List<Uri>> _page(WidgetTester tester, _Port port) async {
  usePhone(tester);
  final opened = <Uri>[];
  await tester.pumpWidget(
    appOn(
      PageScreen(
        port: port,
        org: _org,
        id: 'p1',
        now: () => demoNow,
        openLink: (url) async {
          opened.add(url);
          return true;
        },
      ),
    ),
  );
  await _pump(tester);
  return opened;
}

/// garam answering by path, keeping what was asked.
class _Garam {
  _Garam(this.answers);

  final Map<String, (int, Map<String, Object?>)> answers;
  final asked = <String>[];

  final bodies = <Object?>[];

  Future<(int, Map<String, Object?>)> call(
    String method,
    String path, [
    Object? body,
  ]) async {
    asked.add('$method $path');
    bodies.add(body);
    return answers[path] ?? (404, <String, Object?>{});
  }
}

Map<String, Object?> _wire(
  String id, {
  String? parent,
  String? reserved,
  Map<String, Object?>? more,
}) => {
  'id': id,
  'title': 'title of $id',
  'changedAt': '2026-12-27T01:00:00Z',
  'parent': ?parent,
  'reserved': ?reserved,
  ...?more,
};

Future<CoworkWhy> _why(Future<Object?> read) async {
  try {
    await read;
  } on CoworkRefused catch (refused) {
    return refused.why;
  }
  fail('not refused');
}

void main() {
  group('words of a page', () {
    test('a table is read as the desktop reads one', () {
      final [table as BodyTable, after] = readBody(
        '| a | b | c |\n|:--|:-:|--:|\n| 1 | x \\| y |\n| 1 | 2 | 3 | 4 |',
      );
      expect(table.rows, [
        ['a', 'b', 'c'],
        ['1', 'x | y', ''],
      ]);
      expect(table.align, [CellAlign.start, CellAlign.center, CellAlign.end]);
      expect(after, isA<Paragraph>());
    });

    test('dashes of another count make no table', () {
      expect(readBody('| a | b |\n|---|'), everyElement(isA<Paragraph>()));
    });

    test('lines are read by their marks', () {
      final blocks = readBody(
        '## 할 일\n- [x] 하나\n- 둘\n2. 셋\n> 넷\n> [!note] 다섯\n---\n'
        '```\n# 코드\n```\n[아래](node:abc)\n[f.pdf](file:x)\n<!-- 숨김 -->',
      );
      expect(blocks.map((b) => b.runtimeType), [
        Heading,
        TodoLine,
        ListLine,
        ListLine,
        Quote,
        Note,
        Rule,
        Code,
        PageLine,
        FileLine,
      ]);
    });

    test('HTML is words and a picture is a link to it', () {
      final spans = readSpans(
        '<b>x</b> ![표](https://example.com/p.png)',
        picture: '그림',
      );
      expect(spans.first.text, '<b>x</b> ');
      expect(spans.last.text, '표');
      expect(spans.last.link, 'https://example.com/p.png');
    });

    test('only the web and pages of garam are gone to', () {
      expect(readLink('https://example.com/x'), isA<WebTarget>());
      expect(readLink('http://example.com'), isA<WebTarget>());
      expect((readLink('node:a1') as PageTarget).id, 'a1');
      expect((readLink('#/p/a1') as PageTarget).id, 'a1');
      for (final other in [
        'javascript:alert(1)',
        'file:///etc/hosts',
        'intent://x',
        'tel:100',
        'https:///no-host',
        'node:..',
        'person:u',
        '/relative',
      ]) {
        expect(readLink(other), isNull, reason: other);
      }
    });
  });

  group('garam', () {
    const orgs = <String, Object?>{
      'organizations': [
        {'grn': 'grn:garam:org/zed', 'name': '하늘'},
        {'grn': 'grn:garam:org/shop', 'name': '가게'},
      ],
    };

    test('the first organization by name is read', () async {
      final garam = _Garam({'/v1/orgs': (200, orgs)});
      expect((await GaramCowork(garam.call).org()).slug, 'shop');
    });

    test('a person in none is told so', () async {
      final garam = _Garam({
        '/v1/orgs': (200, {'organizations': <Object?>[]}),
      });
      expect(await _why(GaramCowork(garam.call).org()), CoworkWhy.noOrg);
    });

    test('the lists are asked for as the desktop asks, with GET', () async {
      final garam = _Garam({});
      final cowork = GaramCowork(garam.call);
      await _why(cowork.recent(_org));
      await _why(cowork.shelf(_org));
      await _why(cowork.files(_org, after: 'n'));
      await _why(cowork.page(_org, 'a/b'));
      expect(
        garam.asked,
        containsAll([
          'GET /v1/orgs/shop/cowork/pages?recent=true&pageSize=50',
          'GET /v1/orgs/shop/cowork/pinned-pages',
          'GET /v1/orgs/shop/cowork/page-tree'
              '?withoutTasks=true&withoutFiles=true',
          'GET /v1/orgs/shop/cowork/pages?files=true&pageSize=50&pageToken=n',
          'GET /v1/orgs/shop/cowork/pages/a%2Fb',
        ]),
      );
      expect(garam.asked, everyElement(startsWith('GET ')));
    });

    test('a refusal says what it is', () async {
      const path = '/v1/orgs/shop/cowork/pages/p';
      for (final (status, body, why) in [
        (403, {'reason': 'service.off'}, CoworkWhy.off),
        (403, <String, Object?>{}, CoworkWhy.gone),
        (404, <String, Object?>{}, CoworkWhy.gone),
        (500, <String, Object?>{}, CoworkWhy.failed),
        (
          200,
          _wire('p', more: {'trashedAt': '2026-12-27T01:00:00Z'}),
          CoworkWhy.gone,
        ),
      ]) {
        final garam = _Garam({path: (status, body)});
        expect(await _why(GaramCowork(garam.call).page(_org, 'p')), why);
      }
      final unreached = GaramCowork(
        (_, _, [_]) async => throw const SocketException('down'),
      );
      expect(await _why(unreached.page(_org, 'p')), CoworkWhy.offline);
    });

    test('a change sends what changed, over its version', () async {
      final garam = _Garam({
        '/v1/orgs/shop/cowork/pages/p': (
          200,
          _wire(
            'p',
            more: {
              'body': '남과 나',
              'version': 5,
              'access': {'role': 'edit'},
            },
          ),
        ),
      });
      final page = await GaramCowork(garam.call)
          .change(_org, 'p', version: 3, body: '나');
      expect(garam.asked.first, 'PATCH /v1/orgs/shop/cowork/pages/p');
      expect(garam.bodies.first, {'version': 3, 'body': '나'});
      expect((page.body, page.version, page.canEdit), ('남과 나', 5, true));
    });

    test('a refused change says why', () async {
      const path = '/v1/orgs/shop/cowork/pages/p';
      for (final (status, body, why) in [
        (409, {'reason': 'document.conflict'}, CoworkWhy.changed),
        (400, {'reason': 'document.no_change'}, CoworkWhy.changed),
        (409, <String, Object?>{}, CoworkWhy.refused),
        (400, <String, Object?>{}, CoworkWhy.refused),
        (403, <String, Object?>{}, CoworkWhy.denied),
        (403, {'reason': 'service.off'}, CoworkWhy.off),
        (404, <String, Object?>{}, CoworkWhy.gone),
        (503, <String, Object?>{}, CoworkWhy.failed),
      ]) {
        final garam = _Garam({path: (status, body)});
        expect(
          await _why(
            GaramCowork(garam.call).change(_org, 'p', version: 1, body: 'x'),
          ),
          why,
          reason: '$status $body',
        );
      }
    });

    test('a page is changed only where its access says so', () async {
      Future<bool> canEdit(Map<String, Object?> more) async {
        final garam = _Garam({
          '/v1/orgs/shop/cowork/pages/p': (
            200,
            _wire(
              'p',
              more: {
                'version': 1,
                'access': {'role': 'edit'},
                ...more,
              },
            ),
          ),
        });
        return (await GaramCowork(garam.call).page(_org, 'p')).canEdit;
      }

      expect(await canEdit({}), isTrue);
      expect(
        await canEdit({
          'access': {'role': 'manage'},
        }),
        isTrue,
      );
      for (final not in [
        {
          'access': {'role': 'view'},
        },
        {
          'access': {'role': 'comment'},
        },
        {'access': null},
        {'kind': 'canvas'},
        {'kind': 'file'},
        {'reserved': 'memory'},
        {
          'sheet': {'folder': true},
        },
      ]) {
        expect(await canEdit(not), isFalse, reason: '$not');
      }
    });

    test('nothing of a page is in a log or an error', () async {
      final logged = <String?>[];
      final before = debugPrint;
      debugPrint = (message, {wrapWidth}) => logged.add(message);
      addTearDown(() => debugPrint = before);
      final cowork = GaramCowork(
        (_, _, [_]) async => throw const FormatException('secret title'),
      );
      Object? thrown;
      try {
        await cowork.page(_org, 'p');
      } catch (error) {
        thrown = error;
      }
      debugPrint = before;
      expect('$thrown $logged', isNot(contains('secret')));
      expect(logged, isNotEmpty);
    });

    test("a bot's memory and what is under it are not listed", () async {
      final garam = _Garam({
        '/v1/orgs/shop/cowork/page-tree'
            '?withoutTasks=true&withoutFiles=true': (
          200,
          {
            'pages': [
              _wire('m', reserved: 'memory'),
              _wire('under', parent: 'm'),
              _wire(
                'f',
                more: {
                  'sheet': {'folder': true},
                },
              ),
            ],
          },
        ),
        '/v1/orgs/shop/cowork/pinned-pages': (200, {'pages': <Object?>[]}),
      });
      final shelf = await GaramCowork(garam.call).shelf(_org);
      expect(shelf.tree.map((e) => e.id), ['f']);
      expect(shelf.tree.single.kind, CoworkKind.folder);
    });
  });

  group('the screens', () {
    testWidgets('each side lists what it holds', (tester) async {
      usePhone(tester);
      await pumpApp(tester, startTab: AppTab.cowork);
      await _pump(tester);
      expect(_row, findsOneWidget);

      await tester.tap(find.text('페이지').first);
      await _pump(tester);
      expect(find.text('즐겨찾기'), findsOneWidget);
      expect(find.text('부서별 예산'), findsNothing);
      // The pinned one, then the one in its place.
      await tester.tap(find.bySemanticsLabel('안의 페이지 보기').first);
      await _pump(tester);
      expect(find.text('부서별 예산'), findsOneWidget);

      await tester.tap(find.text('파일'));
      await _pump(tester);
      expect(find.text('1.8 MB'), findsOneWidget);
    });

    testWidgets('nothing is read until Cowork is shown', (tester) async {
      usePhone(tester);
      final port = _Port();
      await pumpApp(tester, cowork: port);
      await _pump(tester);
      expect(port.reads, 0);
    });

    for (final (why, says, again) in [
      (CoworkWhy.failed, '읽지 못했습니다.', true),
      (CoworkWhy.offline, '인터넷에 연결되지 않았습니다.', true),
      (CoworkWhy.gone, '이 문서를 더 볼 수 없습니다.', false),
      (CoworkWhy.off, '이 조직은 Cowork를 켜지 않았습니다.', false),
      (CoworkWhy.noOrg, '속한 조직이 없습니다.', false),
    ]) {
      testWidgets('says ${why.name}', (tester) async {
        final port = _Port()..refusal = why;
        await _page(tester, port);
        expect(find.text(says), findsOneWidget);
        expect(find.text('다시 시도'), again ? findsOneWidget : findsNothing);
      });
    }

    testWidgets('an empty Cowork says so', (tester) async {
      usePhone(tester);
      await pumpApp(
        tester,
        startTab: AppTab.cowork,
        cowork: _Port(empty: true),
      );
      await _pump(tester);
      expect(find.text('아직 문서가 없습니다.'), findsOneWidget);
    });

    testWidgets('offline keeps what was read; gone does not', (tester) async {
      final port = _Port();
      await _page(tester, port);
      expect(_words, findsOneWidget);

      Future<void> again(CoworkWhy why) async {
        port.refusal = why;
        unawaited(
          tester
              .state<RefreshIndicatorState>(find.byType(RefreshIndicator))
              .show(),
        );
        await tester.pump();
        await tester.pump(const Duration(seconds: 1));
        await tester.pump(const Duration(seconds: 1));
      }

      await again(CoworkWhy.offline);
      expect(_words, findsOneWidget);
      expect(find.textContaining('앞서 읽은 내용'), findsOneWidget);

      await again(CoworkWhy.gone);
      expect(_words, findsNothing);
    });

    testWidgets('a link shows where it goes and opens when asked', (
      tester,
    ) async {
      const address = 'https://example.com/a?b=1';
      final opened = await _page(tester, _Port(body: '[보기]($address)'));
      await tester.tapOnText(find.textRange.ofSubstring('보기'));
      await _pump(tester);
      expect(find.text(address), findsOneWidget);
      expect(opened, isEmpty);

      await tester.tap(find.text('열기'));
      await _pump(tester);
      expect(opened, [Uri.parse(address)]);
    });

    testWidgets('another kind of address is words alone', (tester) async {
      await _page(tester, _Port(body: '[눌러](javascript:alert(1))'));
      await tester.tapOnText(find.textRange.ofSubstring('눌러'));
      await _pump(tester);
      expect(find.text('이 링크를 열까요?'), findsNothing);
    });

    testWidgets('no picture is loaded from a page', (tester) async {
      await _page(
        tester,
        _Port(body: '![x](https://example.com/p.png)\n<img src="y">'),
      );
      expect(find.byType(Image), findsNothing);
    });

    testWidgets('the lock drops what was read and asks again', (tester) async {
      usePhone(tester);
      final port = _Port();
      var shut = false;
      late StateSetter set;
      await tester.pumpWidget(
        appOn(
          StatefulBuilder(
            builder: (context, setState) {
              set = setState;
              return LockShut(
                shut: shut,
                child: PageScreen(
                  port: port,
                  org: _org,
                  id: 'p1',
                  now: () => demoNow,
                ),
              );
            },
          ),
        ),
      );
      await _pump(tester);
      expect(_words, findsOneWidget);

      set(() => shut = true);
      await _pump(tester);
      expect(_words, findsNothing);
      expect(port.reads, 1);

      set(() => shut = false);
      await _pump(tester);
      expect(_words, findsOneWidget);
    });

    testWidgets('a locked app holds nothing of Cowork', (tester) async {
      usePhone(tester);
      var now = demoNow;
      final lock = FakeLock();
      await pumpApp(
        tester,
        lock: lock,
        startTab: AppTab.cowork,
        now: () => now,
      );
      await _pump(tester);
      await tester.tap(_row);
      await _pump(tester);
      expect(_words, findsOneWidget);

      lock.passes = false;
      for (final state in [
        AppLifecycleState.inactive,
        AppLifecycleState.hidden,
        AppLifecycleState.paused,
      ]) {
        tester.binding.handleAppLifecycleStateChanged(state);
      }
      now = now.add(const Duration(minutes: 2));
      for (final state in [
        AppLifecycleState.hidden,
        AppLifecycleState.inactive,
        AppLifecycleState.resumed,
      ]) {
        tester.binding.handleAppLifecycleStateChanged(state);
      }
      await _pump(tester);
      await _pump(tester);

      expect(_words, findsNothing);
      expect(_row, findsNothing);
    });

    testWidgets('signing out leaves nothing of Cowork', (tester) async {
      usePhone(tester);
      final session = FakeSession();
      await pumpApp(tester, session: session, startTab: AppTab.cowork);
      await _pump(tester);
      await tester.tap(_row);
      await _pump(tester);
      expect(_words, findsOneWidget);

      await session.signOut();
      await _pump(tester);
      await _pump(tester);

      expect(_words, findsNothing);
      expect(_row, findsNothing);
    });
  });
}
