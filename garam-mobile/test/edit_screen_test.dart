import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/cowork/draft_store.dart';
import 'package:garam_mobile/cowork/sign_out_warning.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/lock_gate.dart';
import 'package:garam_mobile/cowork/cowork_port.dart';
import 'package:garam_mobile/cowork/edit_screen.dart';
import 'package:garam_mobile/cowork/page_screen.dart';
import 'package:garam_mobile/design/back_arrow.dart';

import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_session.dart';
import '../demo/fake_shelf.dart';
import 'pumped_app.dart';

const _org = CoworkOrg(slug: 'shop', name: '가게');
const _body = '## 할 일\n\n- [ ] 단가표\n- 초안\n\n| a |\n|---|\n| 1 |\n\n끝\n';

class _Port extends FakeCowork {
  _Port([this.body = _body]);

  String body;
  var title = '출시';
  var version = 1;
  var canEdit = true;
  CoworkWhy? refusal;
  final sent = <({String? title, String? body})>[];

  /// A change waits for this.
  Completer<void>? held;

  @override
  Future<CoworkPage> page(CoworkOrg org, String id) async => CoworkPage(
    entry: CoworkEntry(
      id: id,
      title: title,
      kind: CoworkKind.page,
      changedAt: demoNow,
      editor: '박서연',
    ),
    body: body,
    version: version,
    canEdit: canEdit,
  );

  @override
  Future<CoworkPage> change(
    CoworkOrg org,
    String id, {
    required int version,
    String? title,
    String? body,
  }) async {
    sent.add((title: title, body: body));
    await held?.future;
    if (refusal case final why?) throw CoworkRefused(why);
    if (version != this.version) {
      throw const CoworkRefused(CoworkWhy.changed);
    }
    this.version++;
    this.title = title ?? this.title;
    this.body = body ?? this.body;
    return page(org, id);
  }
}

Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 5; i++) {
    await tester.pump(const Duration(milliseconds: 200));
  }
}

Future<void> _open(
  WidgetTester tester,
  _Port port, {
  ValueNotifier<bool>? shut,
  DraftStore? drafts,
}) async {
  usePhone(tester);
  // A screen from a run before keeps nothing of itself.
  await tester.pumpWidget(const SizedBox());
  final lock = shut ?? ValueNotifier(false);
  await tester.pumpWidget(
    Drafts(
      store: drafts,
      child: appOn(
        ValueListenableBuilder(
          valueListenable: lock,
          builder: (context, shut, _) => LockShut(
            shut: shut,
            child: Navigator(
              onGenerateRoute: (_) => MaterialPageRoute<void>(
                builder: (_) => PageScreen(
                  port: port,
                  org: _org,
                  id: 'p',
                  now: () => demoNow,
                ),
              ),
            ),
          ),
        ),
      ),
    ),
  );
  await _settle(tester);
}

Future<void> _edit(WidgetTester tester) async {
  await tester.tap(find.text('고치기'));
  await _settle(tester);
}

/// The field that holds [words].
Finder _field(String words) => find.byWidgetPredicate(
  (w) => w is TextField && w.controller!.text.replaceAll('\u200b', '') == words,
);

Future<void> _type(WidgetTester tester, String from, String to) async {
  await tester.enterText(_field(from), '\u200b$to');
  await tester.pump();
}

Future<void> _done(WidgetTester tester) async {
  await tester.tap(find.text('완료'));
  await _settle(tester);
}

Future<void> _press(WidgetTester tester, String tool) async {
  await tester.tap(find.bySemanticsLabel(tool));
  await tester.pump();
}

void main() {
  testWidgets('a person who may only view is told, and cannot edit', (
    tester,
  ) async {
    await _open(tester, _Port()..canEdit = false);
    expect(find.text('보기 권한'), findsOneWidget);
    expect(find.text('고치기'), findsNothing);
  });

  testWidgets('a page opened and left sends nothing', (tester) async {
    final port = _Port();
    await _open(tester, port);
    await _edit(tester);
    await _done(tester);
    expect(port.sent, isEmpty);
    expect(find.byType(EditScreen), findsNothing);
  });

  testWidgets('a line changed is saved, and the rest stays byte for byte', (
    tester,
  ) async {
    final port = _Port();
    await _open(tester, port);
    await _edit(tester);
    await _type(tester, '단가표', '단가표 확인');
    await _done(tester);
    expect(port.body, _body.replaceFirst('단가표', '단가표 확인'));
    expect(find.byType(EditScreen), findsNothing);
    expect(find.textContaining('단가표 확인'), findsOneWidget);
  });

  testWidgets('it is saved a while after the last change', (tester) async {
    final port = _Port();
    await _open(tester, port);
    await _edit(tester);
    await _type(tester, '끝', '끝.');
    expect(port.sent, isEmpty);
    await tester.pump(saveAfter);
    await tester.pump();
    expect(port.sent, hasLength(1));
    expect(find.text('저장됨'), findsOneWidget);
  });

  testWidgets('enter makes the next line of the list; on an empty one it '
      'ends it', (tester) async {
    final port = _Port('- 하나\n');
    await _open(tester, port);
    await _edit(tester);
    await _type(tester, '하나', '하나\n');
    await _settle(tester);
    await _type(tester, '', '둘');
    await _type(tester, '둘', '둘\n');
    await _settle(tester);
    await _type(tester, '', '\n');
    await _settle(tester);
    await _type(tester, '', '셋');
    await _done(tester);
    expect(port.body, '- 하나\n- 둘\n셋\n');
  });

  testWidgets('delete at the start makes a list line words, then joins '
      'them up', (tester) async {
    final port = _Port('하나\n- 둘\n');
    await _open(tester, port);
    await _edit(tester);
    for (var i = 0; i < 2; i++) {
      // The mark before the words goes, and nothing else.
      await tester.enterText(_field('둘'), '둘');
      await _settle(tester);
    }
    await _done(tester);
    expect(port.body, '하나둘\n');
  });

  testWidgets('selecting all and deleting joins nothing', (tester) async {
    final port = _Port('하나\n둘\n');
    await _open(tester, port);
    await _edit(tester);
    await tester.enterText(_field('둘'), '');
    await _done(tester);
    expect(port.body, '하나\n\n');
  });

  testWidgets('the tools change the line written in, and undo goes back', (
    tester,
  ) async {
    final port = _Port('하나\n');
    await _open(tester, port);
    await _edit(tester);
    await tester.tap(_field('하나'));
    await tester.pump();
    await _press(tester, '체크');
    await tester.tap(find.bySemanticsLabel('미완료'));
    await tester.pump();
    await _press(tester, '되돌리기');
    await _done(tester);
    expect(port.body, '- [ ] 하나\n');
  });

  testWidgets('offline says so, keeps the words and sends them later', (
    tester,
  ) async {
    final port = _Port()..refusal = CoworkWhy.offline;
    await _open(tester, port);
    await _edit(tester);
    await _type(tester, '끝', '끝.');
    await tester.pump(saveAfter);
    await tester.pump();
    expect(find.text('연결 끊김, 저장되지 않음'), findsOneWidget);

    port.refusal = null;
    await tester.pump(retryAfter);
    await tester.pump();
    expect(port.body, contains('끝.'));
    expect(find.text('저장됨'), findsOneWidget);
  });

  testWidgets('leaving words that cannot be saved asks first', (tester) async {
    final port = _Port()..refusal = CoworkWhy.offline;
    await _open(tester, port);
    await _edit(tester);
    await _type(tester, '끝', '끝.');

    await tester.binding.handlePopRoute();
    await tester.state<NavigatorState>(find.byType(Navigator).last).maybePop();
    await _settle(tester);
    expect(find.text('저장하지 못한 글이 사라집니다'), findsOneWidget);
    await tester.tap(find.text('계속 쓰기'));
    await _settle(tester);
    expect(_field('끝.'), findsOneWidget);

    await tester.tap(find.bySemanticsLabel('뒤로'));
    await _settle(tester);
    await tester.tap(find.text('버리기'));
    await _settle(tester);
    expect(find.byType(EditScreen), findsNothing);
  });

  testWidgets('the same place changed by both shows both and asks', (
    tester,
  ) async {
    for (final (button, kept) in [('상대 글 남기기', '남의 끝'), ('내 글 남기기', '내 끝')]) {
      final port = _Port();
      await tester.pumpWidget(const SizedBox());
      await _open(tester, port);
      await _edit(tester);
      port
        ..body = _body.replaceFirst('끝', '남의 끝')
        ..version = 2;
      await _type(tester, '끝', '내 끝');
      await _done(tester);

      expect(find.text('같은 곳을 박서연 님도 고쳤습니다'), findsOneWidget);
      expect(find.text('남의 끝'), findsOneWidget);
      expect(find.text('내 끝'), findsOneWidget);
      // Not dismissed by a press outside.
      await tester.tapAt(const Offset(10, 10));
      await _settle(tester);
      expect(port.body, contains('남의 끝'));

      await tester.tap(find.text(button));
      await _settle(tester);
      expect(port.body, _body.replaceFirst('끝', kept));
    }
  });

  testWidgets('undo does not take out what others wrote', (tester) async {
    final port = _Port('하나\n\n둘\n');
    await _open(tester, port);
    await _edit(tester);
    port
      ..body = '하나\n\n남의 둘\n'
      ..version = 2;
    await _type(tester, '하나', '내 하나');
    await tester.pump(saveAfter);
    await _settle(tester);
    expect(_field('남의 둘'), findsOneWidget);

    await _press(tester, '되돌리기');
    await _done(tester);
    expect(port.body, '내 하나\n\n남의 둘\n');
  });

  testWidgets('a lost right ends saving, and the words can be copied', (
    tester,
  ) async {
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.setData') {
          copied = (call.arguments as Map)['text'] as String;
        }
        return null;
      },
    );
    final port = _Port()..refusal = CoworkWhy.denied;
    await _open(tester, port);
    await _edit(tester);
    await _type(tester, '끝', '끝.');
    await tester.pump(saveAfter);
    await tester.pump();

    expect(find.text('고칠 권한이 없어졌습니다'), findsOneWidget);
    expect(find.text('완료'), findsNothing);
    await tester.tap(find.text('내 글 복사'));
    expect(copied, contains('끝.'));
  });

  testWidgets('the lock draws no words, and drops a saved page', (
    tester,
  ) async {
    final shut = ValueNotifier(false);
    final port = _Port()..refusal = CoworkWhy.offline;
    await _open(tester, port, shut: shut);
    await _edit(tester);
    await _type(tester, '끝', '끝.');

    shut.value = true;
    await _settle(tester);
    expect(find.textContaining('단가표'), findsNothing);
    expect(find.byType(TextField), findsNothing);

    // Words not saved yet are still there after.
    shut.value = false;
    await _settle(tester);
    expect(_field('끝.'), findsOneWidget);

    port.refusal = null;
    await tester.pump(retryAfter);
    await _settle(tester);
    shut.value = true;
    await _settle(tester);
    expect(find.byType(EditScreen, skipOffstage: false), findsNothing);
  });

  testWidgets('a choice the lock took away is asked again', (tester) async {
    final shut = ValueNotifier(false);
    final port = _Port();
    await _open(tester, port, shut: shut);
    await _edit(tester);
    port
      ..body = _body.replaceFirst('끝', '남의 끝')
      ..version = 2;
    await _type(tester, '끝', '내 끝');
    await _done(tester);

    shut.value = true;
    await _settle(tester);
    expect(find.text('남의 끝'), findsNothing);

    shut.value = false;
    await _settle(tester);
    expect(find.text('남의 끝'), findsOneWidget);
    expect(port.body, contains('남의 끝'));
  });

  testWidgets('a page saved behind the lock leaves its screen then', (
    tester,
  ) async {
    final shut = ValueNotifier(false);
    final port = _Port()..held = Completer<void>();
    await _open(tester, port, shut: shut);
    await _edit(tester);
    await _type(tester, '끝', '끝.');
    await tester.pump(saveAfter);

    shut.value = true;
    await _settle(tester);
    // Not saved yet, so still held.
    expect(find.byType(EditScreen, skipOffstage: false), findsOneWidget);

    port.held!.complete();
    await _settle(tester);
    expect(find.byType(EditScreen, skipOffstage: false), findsNothing);
  });

  testWidgets('a choice is still drawn while its sheet closes', (tester) async {
    final port = _Port();
    await _open(tester, port);
    await _edit(tester);
    port
      ..body = _body.replaceFirst('끝', '남의 끝')
      ..version = 2;
    await _type(tester, '끝', '내 끝');
    await _done(tester);

    await tester.tap(find.text('상대 글 남기기'));
    await tester.pump(const Duration(milliseconds: 20));
    // A change of the window draws the closing sheet again.
    tester.view.physicalSize = Size(
      tester.view.physicalSize.width,
      tester.view.physicalSize.height - 1,
    );
    await tester.pump(const Duration(milliseconds: 20));
    expect(tester.takeException(), isNull);
    await _settle(tester);
  });

  testWidgets('a screen gone while a save is on its way sends no more', (
    tester,
  ) async {
    final port = _Port()..held = Completer<void>();
    await _open(tester, port);
    await _edit(tester);
    await _type(tester, '끝', '끝.');
    await tester.pump(saveAfter);
    await _type(tester, '끝.', '끝..');

    await tester.pumpWidget(const SizedBox());
    port.held!.complete();
    await _settle(tester);
    expect(port.sent, hasLength(1));
  });

  testWidgets('signing out leaves no editor and sends nothing', (tester) async {
    usePhone(tester);
    final session = FakeSession();
    final port = _Port()..refusal = CoworkWhy.offline;
    await pumpApp(
      tester,
      session: session,
      startTab: AppTab.cowork,
      cowork: port,
    );
    await _settle(tester);
    await tester.tap(find.text('12월 28일 주간 회의').first);
    await _settle(tester);
    await _edit(tester);
    await _type(tester, '끝', '끝.');

    await session.signOut();
    await _settle(tester);
    expect(find.byType(EditScreen, skipOffstage: false), findsNothing);
    final sent = port.sent.length;
    await tester.pump(retryAfter);
    expect(port.sent, hasLength(sent));
  });

  testWidgets('what one account wrote is not sent once another signs in', (
    tester,
  ) async {
    usePhone(tester);
    final session = FakeSession();
    final port = _Port()..held = Completer<void>();
    await pumpApp(
      tester,
      session: session,
      startTab: AppTab.cowork,
      cowork: port,
    );
    await _settle(tester);
    await tester.tap(find.text('12월 28일 주간 회의').first);
    await _settle(tester);
    await _edit(tester);
    await _type(tester, '끝', '끝.');
    await tester.pump(saveAfter);
    await _type(tester, '끝.', '끝..');

    await session.signOut();
    await _settle(tester);
    await session.signIn('다른 사람', 'pw');
    await _settle(tester);
    port.held!.complete();
    await tester.pump(retryAfter);
    await _settle(tester);

    expect(find.byType(EditScreen, skipOffstage: false), findsNothing);
    expect(port.sent, hasLength(1));
  });

  testWidgets('words that could not be saved wait, and are sent later', (
    tester,
  ) async {
    final drafts = DraftStore(MemoryShelf());
    final port = _Port()..refusal = CoworkWhy.offline;
    await _open(tester, port, drafts: drafts);
    await _edit(tester);
    await _type(tester, '끝', '끝.');

    // Leaving asks nothing: the words stay.
    await tester.tap(find.byType(BackArrow));
    await _settle(tester);
    expect(find.byType(EditScreen), findsNothing);
    expect((await drafts.all()).single.body, contains('끝.'));

    // The app is ended and opened again.
    port.refusal = null;
    await _open(tester, port, drafts: drafts);
    expect(find.text('저장하지 않은 글이 있습니다'), findsOneWidget);
    await _edit(tester);
    expect(_field('끝.'), findsOneWidget);
    await tester.pump(saveAfter);
    await _settle(tester);
    expect(port.body, contains('끝.'));
    expect(await drafts.all(), isEmpty);
  });

  testWidgets('words kept are sent over the version they were written over', (
    tester,
  ) async {
    final drafts = DraftStore(MemoryShelf());
    final port = _Port();
    await drafts.slot(_org.slug, 'p').write((
      baseTitle: port.title,
      baseBody: port.body,
      version: port.version,
      title: port.title,
      body: port.body.replaceFirst('끝', '끝.'),
    ));
    port.version++;

    await _open(tester, port, drafts: drafts);
    await _edit(tester);
    await tester.pump(saveAfter);
    await _settle(tester);
    expect(port.body, contains('끝.'));
    expect(await drafts.all(), isEmpty);
  });

  testWidgets('a draft the page already holds is dropped unsaid', (
    tester,
  ) async {
    final drafts = DraftStore(MemoryShelf());
    final port = _Port();
    await drafts.slot(_org.slug, 'p').write((
      baseTitle: port.title,
      baseBody: '옛 글',
      version: port.version - 1,
      title: port.title,
      body: port.body,
    ));
    await _open(tester, port, drafts: drafts);
    expect(find.text('저장하지 않은 글이 있습니다'), findsNothing);
    expect(await drafts.all(), isEmpty);
  });

  testWidgets('words that may no longer be sent are copied or dropped', (
    tester,
  ) async {
    final drafts = DraftStore(MemoryShelf());
    final port = _Port()..canEdit = false;
    await drafts.slot(_org.slug, 'p').write((
      baseTitle: port.title,
      baseBody: port.body,
      version: port.version,
      title: port.title,
      body: '내가 쓴 글',
    ));
    String? copied;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.setData') {
          copied = (call.arguments as Map<Object?, Object?>)['text'] as String?;
        }
        return null;
      },
    );

    await _open(tester, port, drafts: drafts);
    await tester.tap(find.text('내 글 복사'));
    expect(copied, contains('내가 쓴 글'));
    expect(port.sent, isEmpty);

    await tester.tap(find.text('버리기'));
    await _settle(tester);
    await tester.tap(find.text('버리기').last);
    await _settle(tester);
    expect(await drafts.all(), isEmpty);
    expect(find.text('내 글 복사'), findsNothing);
  });

  testWidgets('signing out says which words it drops, and can be taken back', (
    tester,
  ) async {
    usePhone(tester);
    final drafts = DraftStore(MemoryShelf());
    await drafts.slot('a', '1').write((
      baseTitle: '주간 회의',
      baseBody: '',
      version: 1,
      title: '주간 회의',
      body: '적던 글',
    ));
    final session = FakeSession();
    await pumpApp(tester, session: session, drafts: drafts);
    await _settle(tester);
    var signedOut = 0;
    final inside = tester.element(find.byType(Scaffold).first);

    unawaited(signOutWarned(inside, () async => signedOut++));
    await _settle(tester);
    expect(find.textContaining('주간 회의'), findsOneWidget);
    await tester.tap(find.text('취소'));
    await _settle(tester);
    expect(signedOut, 0);

    unawaited(signOutWarned(inside, () async => signedOut++));
    await _settle(tester);
    await tester.tap(find.text('로그아웃'));
    await _settle(tester);
    expect(signedOut, 1);

    await drafts.clear();
    unawaited(signOutWarned(inside, () async => signedOut++));
    await _settle(tester);
    expect(signedOut, 2);
  });
}
