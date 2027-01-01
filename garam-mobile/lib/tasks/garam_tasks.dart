/// The tasks read from and written to garam's API.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../api/garam_api.dart';
import '../api/gaps.dart';
import '../cowork/cowork_port.dart';
import '../cowork/garam_cowork.dart';
import '../host/host_port.dart' show Organization;
import 'tasks_port.dart';

class GaramTasks implements TasksPort {
  GaramTasks(this._call);

  final ApiCall _call;

  late final _feeds = Feeds<TaskList>(() {
    String? me;
    return (pages, donePages) async {
      me ??= await _me();
      return _list(me!, pages, donePages);
    };
  });

  /// The questions being watched, each read again once answered.
  final _questions = <TaskKey, Set<Future<void> Function()>>{};

  @override
  Stream<TaskList> watch() => _feeds.watch();

  @override
  Future<void> more({bool done = false}) =>
      _feeds.more((list) => done ? list.moreDone : list.moreOpen, other: done);

  @override
  Future<void> refresh() => _feeds.refresh();

  Future<String> _me() async {
    final body = await ask(_call, 'GET', apiPath(['me']));
    return text(body['grn']) ?? (throw const ApiRefused(0));
  }

  Future<TaskList> _list(String me, int pages, int donePages) async {
    try {
      final [first, done] = await Future.wait([
        _pages(me, pages, done: false),
        donePages == 0
            ? Future<_Tasks?>.value()
            : _pages(me, donePages, done: true),
      ]);
      final open = first!;
      final counts = switch (open.counts) {
        final Map<String, Object?> counts => counts,
        _ => const <String, Object?>{},
      };
      int count(String stage) => switch (counts[stage]) {
        final int count => count,
        _ => 0,
      };
      // The count of `yours` leaves some of those listed out, so what
      // was read is the least there are.
      final sum =
          count('yours') +
          count('delivered') +
          count('doing') +
          count('waiting');
      final held = open.tasks.length;
      return TaskList(
        open: open.tasks,
        done: done?.tasks ?? const [],
        openCount: open.more && sum > held ? sum : held,
        doneCount: done != null && !done.more
            ? done.tasks.length
            : count('done'),
        moreOpen: open.more,
        moreDone: done?.more ?? count('done') > 0,
        gaps: open.gaps,
      );
    } on ApiRefused catch (refused) {
      if (refused.status != 404) rethrow;
      return const TaskList(
        open: [],
        done: [],
        openCount: 0,
        doneCount: 0,
        gaps: Gaps(absent: true),
      );
    }
  }

  Future<_Tasks> _pages(String me, int pages, {required bool done}) async {
    final tasks = <TaskSummary>[];
    Object? counts;
    var gaps = const Gaps();
    String? token;
    var read = 0;
    do {
      final body = await ask(
        _call,
        'GET',
        apiPath(
          ['me', 'tasks'],
          {if (done) 'done': 'true', 'pageToken': ?token},
        ),
      );
      if (read == 0) {
        counts = body['counts'];
        gaps = gapsOf(body['orgs']);
      }
      for (final task in objects(body['tasks'])) {
        final summary = _summary(task, me);
        if (summary != null) tasks.add(summary);
      }
      token = text(body['nextPageToken']);
      read++;
    } while (token != null && read < pages);
    return (tasks: tasks, counts: counts, gaps: gaps, more: token != null);
  }

  static TaskPerson _person(Object? value) => switch (value) {
    final Map<String, Object?> person => TaskPerson(
      text(person['name']) ?? '',
      look: lookOf(person['look']),
    ),
    _ => const TaskPerson(''),
  };

  static TaskSummary? _summary(Map<String, Object?> task, String me) {
    final org = text(task['org']);
    final id = text(task['id']);
    final stage = TaskStage.values.asNameMap()[task['stage']];
    final last = task['last'];
    final at = time(last is Map ? last['at'] : null) ?? time(task['createdAt']);
    if (org == null || id == null || stage == null || at == null) return null;
    final assignee = task['assignee'];
    return TaskSummary(
      org: org,
      id: id,
      title: text(task['title']) ?? '',
      who: _person(assignee),
      at: at,
      stage: stage,
      asks:
          switch (task['questions']) {
            final int open => open > 0,
            _ => false,
          } ||
          task['answered'] != null,
      requester: _person(task['requestedBy']),
      orgName: text(task['orgName']) ?? org,
      inTurn:
          assignee is Map &&
          assignee['id'] == me &&
          stage != TaskStage.done &&
          (task['status'] != 'review' || stage == TaskStage.yours),
    );
  }

  @override
  Stream<TaskQuestion> question(TaskKey task) {
    final controller = StreamController<TaskQuestion>();
    var asked = 0;
    Future<void> load() async {
      final mine = ++asked;
      try {
        final question = await _question(task);
        if (mine == asked && !controller.isClosed) controller.add(question);
      } on Exception catch (error) {
        if (mine == asked && !controller.isClosed) {
          controller.addError(const TaskRefused());
          debugPrint('question unread: ${error.runtimeType}');
        }
      }
    }

    controller
      ..onListen = () {
        (_questions[task] ??= {}).add(load);
        unawaited(load());
      }
      ..onCancel = () {
        _questions[task]?.remove(load);
        if (_questions[task]?.isEmpty ?? false) _questions.remove(task);
      };
    return controller.stream;
  }

  Future<TaskQuestion> _question(TaskKey key) async {
    final path = ['orgs', key.org, 'tasks', key.id];
    final task = await ask(_call, 'GET', apiPath(path));
    Map<String, Object?>? shown;
    Map<String, Object?>? answered;
    if (task['answered'] case final Map<String, Object?> last) answered = last;
    final open = switch (task['questions']) {
      final int count => count,
      _ => 0,
    };
    if (open > 0 || answered == null) {
      Map<String, Object?>? other;
      String? token;
      do {
        final body = await ask(
          _call,
          'GET',
          apiPath([...path, 'questions'], {'pageToken': ?token}),
        );
        for (final question in objects(body['questions'])) {
          other = question;
          if (question['yours'] == true) {
            shown = question;
            break;
          }
        }
        token = text(body['nextPageToken']);
      } while (shown == null && token != null);
      shown ??= answered ?? other;
    }
    shown ??= answered;
    final id = text(shown?['id']);
    final at = time(shown?['at']);
    final said = text(shown?['text']);
    if (shown == null || id == null || at == null || said == null) {
      throw const ApiRefused(0);
    }
    final answer = shown['answer'];
    final answeredAt = time(answer is Map ? answer['at'] : null);
    return TaskQuestion(
      id: id,
      by: _person(shown['by']),
      space: Organization(text(task['orgName']) ?? key.org),
      at: at,
      text: said,
      buttons: [
        for (final button in objects(shown['buttons']))
          TaskButton(
            text(button['label']) ?? '',
            kind: switch (button['kind']) {
              'primary' => ButtonKind.primary,
              'danger' => ButtonKind.danger,
              _ => ButtonKind.standard,
            },
            note: text(button['note']),
          ),
      ],
      documents: await _titles(key.org, task['links']),
      yours: shown['yours'] == true,
      answered: answer is Map && answeredAt != null
          ? TaskAnswered(
              said: text(answer['label']) ?? text(answer['words']) ?? '',
              by: _person(answer['by']).name,
              at: answeredAt,
            )
          : null,
      withdrawn: shown['withdrawnAt'] != null,
      outside: shown['outside'] != false,
    );
  }

  /// The titles of the pages a task links. One that cannot be read is
  /// left out.
  Future<List<String>> _titles(String org, Object? links) async {
    Future<String?> title(String page) async {
      try {
        final body = await ask(
          _call,
          'GET',
          apiPath(['orgs', org, 'cowork', 'pages', page]),
        );
        return text(body['title']);
      } on Exception catch (error) {
        debugPrint('title unread: ${error.runtimeType}');
        return null;
      }
    }

    final prefix = 'grn:$org/iam/document/';
    final titles = await Future.wait([
      if (links is List)
        for (final link in links.whereType<String>())
          if (link.startsWith(prefix))
            title(link.substring(prefix.length).split('#').first),
    ]);
    return titles.nonNulls.toList();
  }

  @override
  Future<List<TaskOrg>> orgs() => _kept(() async {
    final orgs = <TaskOrg>[];
    String? token;
    do {
      final body = await ask(
        _call,
        'GET',
        apiPath(['orgs'], {'pageToken': ?token}),
      );
      for (final org in objects(body['organizations'])) {
        final grn = text(org['grn']);
        final name = text(org['name']);
        if (grn != null && name != null) {
          orgs.add(TaskOrg(slug: grn.split('/').last, name: name));
        }
      }
      token = text(body['nextPageToken']);
    } while (token != null);
    return orgs..sort((a, b) => a.name.compareTo(b.name));
  });

  @override
  Future<TaskChoices> choices(String org) => _kept(() async {
    final me = await _me();
    final [members, bots] = await Future.wait([
      ask(_call, 'GET', apiPath(['orgs', org, 'members'])),
      ask(_call, 'GET', apiPath(['orgs', org, 'registered-bots'])),
    ]);
    return TaskChoices(
      assignees: [
        for (final member in objects(members['items']))
          if (member['suspendedAt'] == null)
            if ((text(member['userGrn']), text(member['nickname'])) case (
              final grn?,
              final name?,
            ))
              TaskAssignee(grn, TaskPerson(name), me: grn == me),
        for (final bot in objects(bots['bots']))
          if (bot['state'] == 'active')
            if ((text(bot['grn']), text(bot['name'])) case (
              final grn?,
              final name?,
            ))
              TaskAssignee(grn, TaskPerson(name, look: lookOf(bot['look']))),
      ],
      documents: await _documents(org),
    );
  });

  /// The pages changed last, which a task can link. None where Cowork
  /// cannot be read.
  Future<List<TaskDocument>> _documents(String org) async {
    final cowork = GaramCowork((method, path) => _call(method, path));
    try {
      final recent = await cowork.recent(CoworkOrg(slug: org, name: org));
      return [
        for (final page in recent.entries)
          if (page.kind != CoworkKind.folder &&
              page.kind != CoworkKind.room &&
              page.title.isNotEmpty)
            TaskDocument('grn:$org/iam/document/${page.id}', page.title),
      ];
    } on CoworkRefused {
      return const [];
    }
  }

  @override
  Future<void> create(String org, NewTask task) => _kept(() async {
    final due = task.due;
    String two(int n) => '$n'.padLeft(2, '0');
    await ask(_call, 'POST', apiPath(['orgs', org, 'tasks']), {
      'id': task.id,
      'title': task.title,
      'assignee': task.assignee,
      // With buttons the words are the question they answer.
      if (task.buttons.isNotEmpty)
        'ask': {
          'text': task.text,
          'buttons': [
            for (final button in task.buttons)
              {
                'label': button.label,
                'kind': switch (button.kind) {
                  ButtonKind.primary => 'primary',
                  ButtonKind.danger => 'danger',
                  ButtonKind.standard => 'default',
                },
              },
          ],
        }
      else if (task.text.isNotEmpty)
        'text': task.text,
      if (due != null) 'due': '${due.year}-${two(due.month)}-${two(due.day)}',
      if (task.links.isNotEmpty) 'links': task.links,
    });
    unawaited(_feeds.refresh());
  }, linked: task.links.isNotEmpty);

  @override
  Future<void> answer(
    TaskKey task,
    String questionId, {
    int? button,
    String? words,
  }) async {
    void again() {
      for (final load in [...?_questions[task]]) {
        unawaited(load());
      }
      unawaited(_feeds.refresh());
    }

    try {
      await _kept(
        () async => await ask(
          _call,
          'POST',
          apiPath([
            'orgs',
            task.org,
            'tasks',
            task.id,
            'questions',
            questionId,
            'answer',
          ]),
          {'button': ?button, 'words': ?words},
        ),
      );
    } on Exception {
      // It may have been kept, or answered by someone else.
      again();
      rethrow;
    }
    again();
  }

  /// [call] with what it throws put in the port's words. A 404 is an
  /// organization without tasks, unless something [linked] may be what
  /// was not found.
  Future<T> _kept<T>(Future<T> Function() call, {bool linked = false}) async {
    try {
      return await call();
    } on ApiUnanswered {
      throw const TaskUnsure();
    } on ApiRefused catch (refused) {
      throw TaskRefused(notHere: refused.status == 404 && !linked);
    }
  }
}

typedef _Tasks = ({
  List<TaskSummary> tasks,
  Object? counts,
  Gaps gaps,
  bool more,
});
