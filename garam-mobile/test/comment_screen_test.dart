import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/tasks/task_screen.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/l10n/app_localizations.dart';
import 'package:garam_mobile/design/theme.dart';
import 'package:garam_mobile/auth/lock_gate.dart';
import 'package:garam_mobile/comments/comment_screen.dart';
import 'package:garam_mobile/comments/comments_port.dart';
import 'package:garam_mobile/cowork/cowork_port.dart';
import 'package:garam_mobile/cowork/page_screen.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';

import '../demo/fake_comments.dart';
import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_inbox.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';
import 'pumped_app.dart';
import 'scripted_host.dart';

/// Answers what [talk] holds, and fails a reply with [failure].
class _Comments implements CommentsPort {
  _Comments([this.talk]);

  CommentTalk? talk;
  CoworkWhy? why;
  Exception? failure;
  final sent = <(String body, String id)>[];
  final reads = <CommentPlace>[];

  @override
  Future<CommentTalk> read(CommentPlace place) async {
    reads.add(place);
    if (why case final why?) throw CoworkRefused(why);
    return talk ?? demoTalk;
  }

  @override
  Future<List<String>> reply(
    CommentPlace place,
    CommentTalk talk,
    String body, {
    required String id,
  }) async {
    sent.add((body, id));
    if (failure case final failure?) throw failure;
    return const [];
  }

  @override
  Future<void> change(CommentPlace place, String comment, String body) async {}

  @override
  Future<void> delete(CommentPlace place, String comment) async {}

  @override
  Future<List<Mentionable>> mentionable(CommentPlace place) async => const [];
}

InboxRow _row(
  String id, {
  String link = 'grn:o/iam/document/p#comment=c',
  InboxWhat what = InboxWhat.mention,
  String from = '이지민',
  int minute = 0,
}) => InboxRow(
  id: id,
  link: link,
  at: demoNow.subtract(Duration(minutes: 60 - minute)),
  what: what,
  title: '행사 안내',
  from: InboxSender(from, from),
  org: 'o',
  orgName: '세움',
);

Future<FakeInbox> _open(
  WidgetTester tester,
  _Comments comments, {
  List<InboxRow>? rows,
}) async {
  usePhone(tester);
  final inbox = FakeInbox(InboxList(rows: rows ?? [_row('a')]));
  await tester.pumpWidget(
    GaramApp(
      host: ScriptedHost(const [], home: const HostHome()),
      lock: FakeLock(on: false),
      session: FakeSession(),
      cowork: FakeCowork(),
      tasks: FakeTasks(),
      inbox: inbox,
      comments: comments,
      startTab: AppTab.home,
      locale: const Locale('ko'),
      now: () => demoNow,
    ),
  );
  await tester.pump(const Duration(milliseconds: 300));
  await tester.tap(find.text('행사 안내'));
  await _turned(tester);
  return inbox;
}

Future<void> _turned(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Future<void> _say(WidgetTester tester, String words) async {
  await tester.enterText(find.byType(TextField), words);
  await tester.testTextInput.receiveAction(TextInputAction.send);
  await _turned(tester);
}

void main() {
  testWidgets('a comment row opens its conversation, and is read', (
    tester,
  ) async {
    final comments = _Comments();
    final inbox = await _open(
      tester,
      comments,
      rows: [
        _row('a'),
        _row('b', from: '박서연', minute: 15, what: InboxWhat.reply),
      ],
    );
    expect(find.byType(CommentScreen), findsOneWidget);
    expect(find.byType(PageScreen), findsNothing);
    expect(find.text('박서연 외 1명'), findsOneWidget);
    expect(find.text('댓글로 답장'), findsOneWidget);
    expect(comments.reads.single.comment, 'c');
    expect(inbox.marked, ['a', 'b']);
    await tester.tap(find.text('문서 열기'));
    await _turned(tester);
    expect(find.byType(PageScreen), findsOneWidget);
  });

  testWidgets('a task comment leads to its task, not to a document', (
    tester,
  ) async {
    final comments = _Comments();
    await _open(
      tester,
      comments,
      rows: [_row('a', link: 'grn:o/iam/task/t#comment=c')],
    );
    expect(find.byType(CommentScreen), findsOneWidget);
    expect(comments.reads.single.task, true);
    expect(find.text('문서 열기'), findsNothing);
    await tester.tap(find.text('할 일 열기'));
    await _turned(tester);
    expect(find.byType(TaskScreen), findsOneWidget);
  });

  testWidgets('a copy of a personal page opens no screen', (tester) async {
    final comments = _Comments();
    await _open(
      tester,
      comments,
      rows: [_row('a', link: 'grn:root/iam/document/p#comment=c')],
    );
    expect(find.byType(CommentScreen), findsNothing);
  });

  testWidgets('without the right to comment there is no box', (tester) async {
    await _open(
      tester,
      _Comments(CommentTalk(title: '행사', said: demoTalk.said)),
    );
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('what is gone is said so, with no way into it', (tester) async {
    await _open(tester, _Comments()..why = CoworkWhy.gone);
    expect(find.text('이 문서를 더 볼 수 없습니다.'), findsOneWidget);
    expect(find.text('문서 열기'), findsNothing);
    expect(find.byType(TextField), findsNothing);
  });

  testWidgets('a deleted comment keeps the way to its page', (tester) async {
    await _open(
      tester,
      _Comments(const CommentTalk(title: '행사', none: NoComment.gone)),
    );
    expect(find.text('이 댓글을 더 볼 수 없습니다.'), findsOneWidget);
    expect(find.text('문서 열기'), findsOneWidget);
  });

  testWidgets('a reply that went empties the box and reads again', (
    tester,
  ) async {
    final comments = _Comments();
    await _open(tester, comments);
    await _say(tester, '  좋아요  ');
    expect(comments.sent.single.$1, '좋아요');
    expect(find.text('좋아요'), findsNothing);
    expect(comments.reads, hasLength(2));
  });

  testWidgets('an unsure reply keeps the words and is not sent again', (
    tester,
  ) async {
    final comments = _Comments()..failure = const ReplyUnsure();
    await _open(tester, comments);
    await _say(tester, '좋아요');
    await tester.pump(const Duration(minutes: 1));
    expect(comments.sent, hasLength(1));
    expect(find.text('좋아요'), findsOneWidget);
    expect(find.textContaining('이미 보내졌을 수 있습니다'), findsOneWidget);
    // The same words go under the same ID, and others under another.
    await _say(tester, '좋아요');
    await _say(tester, '싫어요');
    expect(comments.sent[1].$2, comments.sent[0].$2);
    expect(comments.sent[2].$2, isNot(comments.sent[0].$2));
  });

  testWidgets('a refused reply says it did not go', (tester) async {
    final comments = _Comments()..failure = const ReplyRefused();
    await _open(tester, comments);
    await _say(tester, '좋아요');
    expect(find.text('보내지 못했습니다.'), findsOneWidget);
    expect(find.text('좋아요'), findsOneWidget);
  });

  testWidgets('a named person is words alone, and a link asks first', (
    tester,
  ) async {
    await _open(
      tester,
      _Comments(
        CommentTalk(
          title: '행사',
          said: [
            Said(
              id: 'c',
              name: '이지민',
              at: demoNow,
              body: '[@샘](person:g) [여기](https://example.com)',
            ),
          ],
        ),
      ),
    );
    final words = find.text('@샘 여기', findRichText: true);
    final spans = <TextSpan>[];
    tester.widget<RichText>(words).text.visitChildren((span) {
      if (span case final TextSpan span when span.text != null) spans.add(span);
      return true;
    });
    TextSpan of(String text) => spans.firstWhere((each) => each.text == text);
    expect(of('@샘').recognizer, isNull);
    (of('여기').recognizer! as TapGestureRecognizer).onTap!();
    await _turned(tester);
    expect(find.text('이 링크를 열까요?'), findsOneWidget);
  });

  testWidgets('a locked app drops what was read', (tester) async {
    usePhone(tester);
    final comments = _Comments();
    Widget app(bool shut) => MaterialApp(
      locale: const Locale('ko'),
      localizationsDelegates: Words.localizationsDelegates,
      supportedLocales: Words.supportedLocales,
      theme: garamTheme(Brightness.light),
      home: LockShut(
        shut: shut,
        child: CommentScreen(
          port: comments,
          cowork: FakeCowork(),
          place: const CommentPlace(
            org: 'o',
            orgName: '세움',
            id: 'p',
            comment: 'c',
          ),
          title: '행사 안내',
          now: () => demoNow,
          onOpenPlace: (_) {},
        ),
      ),
    );
    await tester.pumpWidget(app(false));
    await _turned(tester);
    expect(find.text('1월 매장 행사 안내'), findsOneWidget);
    await tester.pumpWidget(app(true));
    await tester.pump();
    expect(find.text('1월 매장 행사 안내'), findsNothing);
    expect(find.text('문서 열기'), findsNothing);
    await tester.pumpWidget(app(false));
    await _turned(tester);
    expect(comments.reads, hasLength(2));
  });
}
