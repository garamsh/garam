import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:garam_mobile/comments/comment_screen.dart';
import 'package:garam_mobile/comments/comments_port.dart';
import 'package:garam_mobile/comments/garam_comments.dart';
import 'package:garam_mobile/comments/mentions.dart';
import 'package:garam_mobile/design/theme.dart';
import 'package:garam_mobile/host/host_port.dart' show Organization;
import 'package:garam_mobile/l10n/app_localizations.dart';
import 'package:garam_mobile/tasks/garam_tasks.dart';
import 'package:garam_mobile/tasks/new_task_screen.dart';
import 'package:garam_mobile/tasks/task_screen.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_comments.dart';
import '../demo/fake_cowork.dart';
import '../demo/fake_host.dart';
import '../demo/fake_tasks.dart';
import 'fake_api.dart';
import 'pumped_app.dart';

const TaskKey _key = (org: 'o', id: 't');
const _path = '/v1/orgs/o/tasks/t';
const _sharing = '/v1/orgs/o/cowork/nodes/d/sharing';
const _link = 'grn:o/iam/document/d';

Map<String, Object?> _task([Map<String, Object?> over = const {}]) => {
  'org': 'o',
  'orgName': '세움',
  'id': 't',
  'version': 3,
  'title': '옮기기',
  'text': '글',
  'stage': 'doing',
  'status': 'doing',
  'assignee': {'id': 'a', 'name': '로아'},
  'requestedBy': {'id': 'me', 'name': '샘'},
  'last': {'id': 'm7'},
  'links': <String>[],
  'questions': 0,
  'moves': <String>[],
  ...over,
};

Map<String, Object?> _question(
  String id, {
  String by = 'me',
  Object? answer,
  String? withdrawnAt,
}) => {
  'id': id,
  'by': {'id': by, 'name': by},
  'at': '2027-01-01T05:00:00Z',
  'text': '질문 $id',
  'buttons': <Object>[],
  'answer': ?answer,
  'withdrawnAt': ?withdrawnAt,
};

FakeApi _api([Map<String, Object?> over = const {}]) => FakeApi()
  ..answer('GET /v1/me', {'grn': 'me'})
  ..answer('GET $_path', _task(over))
  ..answer('GET $_path/questions', {'questions': <Object>[]})
  ..answer('GET /v1/orgs/o/cowork/pages/d', {'title': '사양표'});

Future<OpenTask> _read(FakeApi api) => GaramTasks(api.call).open(_key).first;

Iterable<Object?> _sent(FakeApi api, String route) => [
  for (final (method, path, body) in api.asked)
    if ('$method ${path.path}' == route) body,
];

// The screens.

OpenTask _open({
  bool writes = true,
  bool deletes = false,
  bool asked = false,
  bool unreadable = false,
  TaskQuestion? question,
}) => OpenTask(
  key: _key,
  orgName: '세움',
  title: '제목',
  text: '본문',
  unreadable: unreadable,
  stage: TaskStage.doing,
  assignee: const TaskPerson('진'),
  requester: const TaskPerson('샘'),
  over: 'over',
  version: 1,
  writes: writes,
  deletes: deletes,
  asked: asked,
  people: const [Mentionable('g1', '박서연'), Mentionable('g2', '이지민')],
  question: question,
);

final _mine = TaskQuestion(
  id: 'q',
  by: const TaskPerson('샘'),
  space: const Organization('세움'),
  at: demoNow,
  text: '인쇄해도 될까요?',
  outside: false,
  withdrawal: const Withdrawal(answerer: '박서연'),
);

CommentTalk get _talk => CommentTalk(
  mayReply: true,
  said: [
    Said(id: 'c1', name: '이지민', at: demoNow, body: '남의 말'),
    Said(
      id: 'c2',
      name: '샘',
      at: demoNow,
      body: '[@박서연](person:g1) 내 말',
      mine: true,
    ),
  ],
);

Widget _app(Widget home) => MaterialApp(
  theme: garamTheme(Brightness.light),
  locale: const Locale('ko'),
  localizationsDelegates: Words.localizationsDelegates,
  supportedLocales: Words.supportedLocales,
  home: home,
);

Future<void> _turn(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Future<(FakeTasks, FakeComments)> _show(
  WidgetTester tester,
  OpenTask task, {
  FakeTasks? tasks,
}) async {
  usePhone(tester, size: const Size(390, 1200));
  final port = (tasks ?? FakeTasks())..shown = task;
  final comments = FakeComments(_talk);
  await tester.pumpWidget(
    _app(
      TaskScreen(
        tasks: port,
        comments: comments,
        cowork: FakeCowork(),
        task: _key,
        now: () => demoNow,
      ),
    ),
  );
  await _turn(tester);
  return (port, comments);
}

Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.tap(finder.last);
  await _turn(tester);
}

Future<void> _press(WidgetTester tester, String text) =>
    _tap(tester, find.text(text));

Finder _editTitle() => find.widgetWithText(TextField, '제목').last;

bool _canSave(WidgetTester tester) =>
    tester.widget<FilledButton>(find.byType(FilledButton)).enabled;

Future<void> _toEdit(WidgetTester tester) async {
  await _tap(tester, find.byTooltip('더 보기'));
  await _press(tester, '제목과 내용 고치기');
}

Finder _more() => find.byTooltip('댓글 더 보기');

void main() {
  group('garam', () {
    test('only what changed is written, over the version read', () async {
      final api = _api()..answer('PATCH $_path', _task());
      final tasks = GaramTasks(api.call);
      await tasks.write(await _read(api), title: '새 제목');
      expect(_sent(api, 'PATCH $_path').single, {
        'version': 3,
        'title': '새 제목',
      });
      api.answer('PATCH $_path', {'error': 'task.changed'}, 409);
      await expectLater(
        tasks.write(await _read(api), text: '새 글'),
        throwsA(isA<TaskRefused>().having((e) => e.changed, 'changed', true)),
      );
    });

    test('the people of a task are those a comment can call', () async {
      final task = await _read(
        _api({
          'people': [
            {'id': 'me', 'name': '샘'},
            {'id': 'a', 'name': '로아', 'bot': true},
          ],
        }),
      );
      expect([for (final one in task.people) one.ref], ['a']);
      expect(task.asked, isTrue);
    });

    test('an open question the person asked can be taken back, and comes '
        'before an answered one', () async {
      final answered = _question(
        'q0',
        answer: {'words': '네', 'at': '2027-01-01T05:00:00Z'},
      );
      final api = _api({'questions': 1, 'answered': answered})
        ..answer('GET $_path/questions', {
          'questions': [_question('q1'), answered],
        });
      final question = (await _read(api)).question!;
      expect(question.id, 'q1');
      expect(question.withdrawal!.answerer, '로아');
      expect(question.withdrawal!.resumes, isFalse);
    });

    test('a question of another, or one taken back, cannot be', () async {
      for (final other in [
        _question('q1', by: 'r'),
        _question('q1', withdrawnAt: '2027-01-01T05:00:00Z'),
      ]) {
        final api = _api({'questions': 1})
          ..answer('GET $_path/questions', {
            'questions': [other],
          });
        expect((await _read(api)).question!.withdrawal, isNull);
      }
    });

    test('the assignee taking theirs back sets the task going again', () async {
      final api =
          _api({
            'questions': 1,
            'assignee': {'id': 'me', 'name': '샘'},
            'requestedBy': {'id': 'r', 'name': '진'},
          })..answer('GET $_path/questions', {
            'questions': [_question('q1')],
          });
      final withdrawal = (await _read(api)).question!.withdrawal!;
      expect((withdrawal.answerer, withdrawal.resumes), ('진', true));
    });

    test('giving a task answers the pages its assignee cannot read that '
        'the person may share', () async {
      final api = _api()
        ..answer('POST $_path/moves', {
          ..._task(),
          'unshared': [
            {'link': _link, 'mayShare': true},
            // One the person reads and may not share.
            {'link': '$_link#other', 'mayShare': false},
          ],
        });
      final tasks = GaramTasks(api.call);
      final share = (await tasks.assign(await _read(api), 'a'))!;
      expect((share.assignee, share.name), ('a', '로아'));
      expect([for (final page in share.documents) page.title], ['사양표']);
    });

    const ask = TaskShare(
      task: _key,
      assignee: 'a',
      name: '로아',
      documents: [TaskDocument(_link, '사양표')],
    );

    test('theirs is raised, and everyone else keeps what they '
        'have', () async {
      final api = _api()
        ..answer('GET $_sharing', {
          'shares': [
            {'recipient': 'm', 'role': 'manage'},
            {'recipient': 'v', 'role': 'view', 'pageOnly': true},
            {'recipient': 'a', 'role': 'view'},
          ],
        })
        ..answer('PUT $_sharing', {});
      await GaramTasks(api.call).share(ask, _link);
      expect(_sent(api, 'PUT $_sharing').single, {
        'shares': [
          {'recipient': 'm', 'role': 'manage'},
          {'recipient': 'v', 'role': 'view', 'pageOnly': true},
          {'recipient': 'a', 'role': 'edit'},
        ],
      });
    });

    test('a share they have is raised as far as it reaches', () async {
      for (final had in [
        {'recipient': 'a', 'role': 'comment'},
        {'recipient': 'a', 'role': 'view', 'pageOnly': true},
      ]) {
        final api = _api()
          ..answer('GET $_sharing', {
            'shares': [had],
          })
          ..answer('PUT $_sharing', {});
        await GaramTasks(api.call).share(ask, _link);
        expect(_sent(api, 'PUT $_sharing').single, {
          'shares': [
            {...had, 'role': 'edit'},
          ],
        });
      }
    });

    test('a new share is of the page alone', () async {
      final api = _api()
        ..answer('GET $_sharing', {'shares': <Object>[]})
        ..answer('PUT $_sharing', {});
      await GaramTasks(api.call).share(ask, _link);
      expect(_sent(api, 'PUT $_sharing').single, {
        'shares': [
          {'recipient': 'a', 'role': 'edit', 'pageOnly': true},
        ],
      });
    });

    test('one who may already edit is not shared with again', () async {
      final api = _api()
        ..answer('GET $_sharing', {
          'shares': [
            {'recipient': 'a', 'role': 'edit'},
          ],
        });
      await GaramTasks(api.call).share(ask, _link);
      expect(_sent(api, 'PUT $_sharing'), isEmpty);
    });

    test('nothing is shared with one the task has left', () async {
      final api = _api({
        'assignee': {'id': 'b', 'name': '진'},
      });
      await expectLater(
        GaramTasks(api.call).share(ask, _link),
        throwsA(
          isA<TaskRefused>().having((e) => e.reassigned, 'reassigned', true),
        ),
      );
      expect(_sent(api, 'PUT $_sharing'), isEmpty);
    });

    const place = CommentPlace(org: 'o', orgName: '세움', id: 't', task: true);
    const comments = '$_path/comments';

    test('the person\'s own comments are marked, changed and '
        'deleted', () async {
      final api = _api()
        ..answer('GET $comments', {
          'comments': [
            for (final by in ['me', 'r'])
              {
                'id': by,
                'by': {'id': by, 'name': by},
                'at': '2027-01-01T05:00:00Z',
                'body': '말',
              },
          ],
        })
        ..answer('PATCH $comments/c', {})
        ..answer('DELETE $comments/c', {}, 204);
      final port = GaramComments(api.call);
      final talk = await port.read(place);
      expect([for (final said in talk.said) said.mine], [true, false]);
      await port.change(place, 'c', '고친 말');
      await port.delete(place, 'c');
      expect(_sent(api, 'PATCH $comments/c').single, {'body': '고친 말'});
      expect(api.asksOf('DELETE $comments/c'), hasLength(1));
    });

    test('a reply answers whom it did not tell, by name', () async {
      final api = _api()
        ..answer('POST $comments', {
          'unreached': ['g1'],
        }, 201);
      final told = await GaramComments(
        api.call,
      ).reply(place, const CommentTalk(), '[@박서연](person:g1) 봐 주세요', id: 'i');
      expect(told, ['박서연']);
    });
  });

  group('mentions', () {
    test('a picked name is written as a mention, and read back', () {
      const picked = [(ref: 'g1', name: '박서연'), (ref: 'g2', name: '박')];
      final body = mention('@박서연 @박 @모름', picked);
      expect(body, '[@박서연](person:g1) [@박](person:g2) @모름');
      expect(unmention(body).$1, '@박서연 @박 @모름');
      expect(unmention(body).$2, picked);
    });

    test('a name is a mention only as often as it was picked', () {
      const picked = [(ref: 'g', name: 'Kim')];
      expect(mention('@Kim @Kim', picked), '[@Kim](person:g) @Kim');
    });

    test('a name that goes on in Latin or digits is another', () {
      const picked = [(ref: 'g', name: 'Kim')];
      expect(
        mention('@Kimberly @Kim2 @Kim', picked),
        '@Kimberly @Kim2 [@Kim](person:g)',
      );
      expect(mention('@Kim님', picked), '[@Kim](person:g)님');
      expect(mention('@Kim에게', picked), '[@Kim](person:g)에게');
    });

    test('a name with brackets stays one mention', () {
      final body = mention('@[a]', const [(ref: 'g', name: '[a]')]);
      expect(mentionNames(body), {'g': '[a]'});
    });
  });

  group('title and text', () {
    testWidgets('only what changed is saved', (tester) async {
      final (tasks, _) = await _show(tester, _open());
      await _toEdit(tester);
      expect(_canSave(tester), isFalse);
      await tester.enterText(_editTitle(), '새 제목');
      await tester.pump();
      await _press(tester, '저장');
      expect(tasks.changes.single, ('write', ('새 제목', null)));
      expect(find.text('저장'), findsNothing);
    });

    testWidgets('a task changed meanwhile keeps the words', (tester) async {
      final tasks = FakeTasks()..unchanged = const TaskRefused(changed: true);
      await _show(tester, _open(), tasks: tasks);
      await _toEdit(tester);
      await tester.enterText(_editTitle(), '새 제목');
      await tester.pump();
      await _press(tester, '저장');
      expect(find.text('할 일이 바뀌었습니다. 다시 읽어 주세요.'), findsOneWidget);
      expect(find.text('새 제목'), findsOneWidget);
    });

    testWidgets('closing with changes asks first', (tester) async {
      final (tasks, _) = await _show(tester, _open());
      await _toEdit(tester);
      await tester.enterText(_editTitle(), '새 제목');
      await _tap(tester, find.byTooltip('닫기'));
      await _press(tester, '계속 고치기');
      expect(find.text('새 제목'), findsOneWidget);
      await tester.binding.handlePopRoute();
      await _turn(tester);
      await _press(tester, '버리기');
      expect(find.text('저장'), findsNothing);
      expect(tasks.changes, isEmpty);
    });

    testWidgets('is not offered where it cannot be written', (tester) async {
      await _show(tester, _open(writes: false, deletes: true));
      await _tap(tester, find.byTooltip('더 보기'));
      expect(find.text('제목과 내용 고치기'), findsNothing);
    });

    testWidgets('is not offered for words that do not open', (tester) async {
      await _show(tester, _open(unreadable: true, deletes: true));
      await _tap(tester, find.byTooltip('더 보기'));
      expect(find.text('제목과 내용 고치기'), findsNothing);
    });
  });

  group('comments', () {
    testWidgets('only one\'s own has more', (tester) async {
      await _show(tester, _open());
      expect(_more(), findsOneWidget);
    });

    testWidgets('whoever asked may delete another\'s, and no more', (
      tester,
    ) async {
      await _show(tester, _open(asked: true));
      expect(_more(), findsNWidgets(2));
      await _tap(tester, _more().first);
      expect(find.text('고치기'), findsNothing);
      expect(find.text('삭제'), findsOneWidget);
    });

    testWidgets('changing one leaves the words being written', (tester) async {
      final (_, comments) = await _show(tester, _open());
      await tester.enterText(find.byType(TextField), '쓰던 말');
      await _tap(tester, _more());
      await _press(tester, '고치기');
      expect(find.text('댓글 고치기'), findsOneWidget);
      expect(
        tester.widget<TextField>(find.byType(TextField)).controller?.text,
        '@박서연 내 말',
      );
      await tester.enterText(find.byType(TextField), '@박서연 고친 말');
      await tester.pump();
      await _tap(tester, find.byTooltip('보내기'));
      expect(comments.written.single, (
        'change',
        ('c2', '[@박서연](person:g1) 고친 말'),
      ));
      expect(find.text('댓글 고치기'), findsNothing);
      expect(find.text('쓰던 말'), findsOneWidget);
    });

    testWidgets('stopping with changed words asks first', (tester) async {
      await _show(tester, _open());
      await _tap(tester, _more());
      await _press(tester, '고치기');
      await tester.enterText(find.byType(TextField).last, '고친 말');
      await tester.pump();
      for (final stop in [
        () => _tap(tester, find.byTooltip('고치기 그만두기')),
        () async {
          await tester.binding.handlePopRoute();
          await tester.pumpAndSettle();
        },
      ]) {
        await stop();
        expect(find.text('고친 내용을 버릴까요?'), findsOneWidget);
        await _press(tester, '계속 고치기');
        expect(find.text('고친 말'), findsOneWidget);
      }
      await _tap(tester, find.byTooltip('고치기 그만두기'));
      await _press(tester, '버리기');
      expect(find.text('댓글 고치기'), findsNothing);
    });

    testWidgets('stopping with the words as they were asks nothing', (
      tester,
    ) async {
      await _show(tester, _open());
      await _tap(tester, _more());
      await _press(tester, '고치기');
      await _tap(tester, find.byTooltip('고치기 그만두기'));
      expect(find.text('고친 내용을 버릴까요?'), findsNothing);
      expect(find.text('댓글 고치기'), findsNothing);
    });

    testWidgets('one left as it was is not sent', (tester) async {
      final (_, comments) = await _show(tester, _open());
      await _tap(tester, _more());
      await _press(tester, '고치기');
      await _tap(tester, find.byTooltip('보내기'));
      expect(comments.written, isEmpty);
      expect(find.text('댓글 고치기'), findsNothing);
    });

    testWidgets('a change that did not go keeps the words', (tester) async {
      final (_, comments) = await _show(tester, _open());
      comments.unwritten = const ReplyRefused();
      await _tap(tester, _more());
      await _press(tester, '고치기');
      await tester.enterText(find.byType(TextField), '고친 말');
      await tester.pump();
      await _tap(tester, find.byTooltip('보내기'));
      expect(find.text('댓글을 바꾸지 못했습니다.'), findsOneWidget);
      expect(find.text('고친 말'), findsOneWidget);
    });

    testWidgets('deleting asks first', (tester) async {
      final (_, comments) = await _show(tester, _open());
      await _tap(tester, _more());
      await _press(tester, '삭제');
      await _press(tester, '취소');
      expect(comments.written, isEmpty);
      await _tap(tester, _more());
      await _press(tester, '삭제');
      await _press(tester, '삭제');
      expect(comments.written.single, ('delete', 'c2'));
    });

    testWidgets('typing @ offers the people of the task', (tester) async {
      final (_, comments) = await _show(tester, _open());
      await tester.enterText(find.byType(TextField), '봐 주세요 @이');
      await _turn(tester);
      expect(find.text('박서연'), findsNothing);
      await _press(tester, '이지민');
      expect(find.text('봐 주세요 @이지민 '), findsOneWidget);
      await _tap(tester, find.byTooltip('보내기'));
      expect(comments.written.single, ('reply', '봐 주세요 [@이지민](person:g2)'));
    });

    testWidgets('a reply on a page calls those of the organization', (
      tester,
    ) async {
      usePhone(tester);
      final comments = FakeComments(const CommentTalk(mayReply: true))
        ..callable = const [Mentionable('g9', '최유진')]
        ..unreached = ['최유진'];
      await tester.pumpWidget(
        _app(
          CommentScreen(
            port: comments,
            cowork: FakeCowork(),
            place: const CommentPlace(org: 'o', orgName: '세움', id: 'p'),
            title: '행사',
            from: null,
            others: 0,
            now: () => demoNow,
          ),
        ),
      );
      await _turn(tester);
      await tester.enterText(find.byType(TextField), '@');
      await _turn(tester);
      await _press(tester, '최유진');
      await tester.testTextInput.receiveAction(TextInputAction.send);
      await _turn(tester);
      expect(comments.written.single, ('reply', '[@최유진](person:g9)'));
      expect(find.text('최유진 님은 이 페이지를 볼 수 없어 알림이 가지 않습니다.'), findsOneWidget);
    });
  });

  group('taking a question back', () {
    testWidgets('asks first and says it was', (tester) async {
      final (tasks, _) = await _show(tester, _open(question: _mine));
      await _press(tester, '질문 거두기');
      expect(find.textContaining('박서연 님은 더 답할 수 없습니다.'), findsOneWidget);
      await _press(tester, '취소');
      expect(tasks.changes, isEmpty);
      await _press(tester, '질문 거두기');
      await _press(tester, '거두기');
      expect(tasks.changes.single, ('withdraw', 'q'));
      expect(find.text('질문을 거두었습니다'), findsOneWidget);
      expect(find.text('질문 거두기'), findsNothing);
    });

    testWidgets('one answered meanwhile says nothing of its own', (
      tester,
    ) async {
      final tasks = FakeTasks()..unchanged = const TaskRefused(changed: true);
      await _show(tester, _open(question: _mine), tasks: tasks);
      await _press(tester, '질문 거두기');
      await _press(tester, '거두기');
      expect(find.textContaining('할 일이 바뀌었습니다'), findsNothing);
      expect(find.text('질문을 거두었습니다'), findsNothing);
    });
  });

  group('sharing what is linked', () {
    const share = TaskShare(
      task: _key,
      assignee: 'a',
      name: '로아',
      documents: [TaskDocument('l1', '소개 글'), TaskDocument('l2', '사양표')],
    );

    Future<FakeTasks> make(WidgetTester tester, FakeTasks tasks) async {
      usePhone(tester);
      await tester.pumpWidget(
        _app(
          Builder(
            builder: (context) => TextButton(
              onPressed: () => Navigator.of(context).push(
                MaterialPageRoute<void>(
                  builder: (_) => NewTaskScreen(
                    tasks: tasks,
                    orgs: tasks.organizations,
                    now: () => demoNow,
                  ),
                ),
              ),
              child: const Text('새로'),
            ),
          ),
        ),
      );
      await _press(tester, '새로');
      await tester.enterText(find.byType(TextField).first, '확인');
      await _turn(tester);
      await _press(tester, '만들기');
      return tasks;
    }

    testWidgets('is asked once a task is made', (tester) async {
      final tasks = await make(tester, FakeTasks()..unshared = share);
      expect(find.text('로아에게 이 문서도 공유할까요?'), findsOneWidget);
      await _press(tester, '공유');
      expect(tasks.sharedPages, ['l1', 'l2']);
      expect(find.text('로아에게 이 문서도 공유할까요?'), findsNothing);
    });

    testWidgets('shares nothing where it is said no', (tester) async {
      final tasks = await make(tester, FakeTasks()..unshared = share);
      await _press(tester, '안 함');
      expect(tasks.sharedPages, isEmpty);
    });

    testWidgets('keeps what is left and says why', (tester) async {
      final tasks = await make(
        tester,
        FakeTasks()
          ..unshared = share
          ..unshares = const TaskRefused(),
      );
      await _press(tester, '공유');
      expect(find.text('공유하지 못했습니다.'), findsOneWidget);
      expect(find.text('소개 글'), findsNothing);
      expect(find.text('사양표'), findsOneWidget);
      await _press(tester, '공유');
      expect(tasks.sharedPages, ['l1', 'l2']);
    });
  });
}
