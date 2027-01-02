/// The tasks read from and written to garam's API.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../api/garam_api.dart';
import '../api/gaps.dart';
import '../comments/comments_port.dart' show Mentionable;
import '../cowork/cowork_port.dart';
import '../cowork/garam_cowork.dart';
import '../host/host_port.dart' show Organization;
import 'tasks_port.dart';

class GaramTasks implements TasksPort {
  GaramTasks(this._call);

  final ApiCall _call;

  late final _feeds = Feeds<TaskList>(() => _reader(null));

  Future<TaskList> Function(int, int) _reader(String? org) {
    String? me;
    return (pages, donePages) async {
      me ??= await _me();
      return _list(me!, org, pages, donePages);
    };
  }

  /// What is watched of one task, each read again once it changes.
  final _watched = <TaskKey, Set<Future<void> Function()>>{};

  /// How often what shows a bot's start is read again, which no change
  /// of the task tells of.
  static const _again = Duration(seconds: 15);

  @override
  Stream<TaskList> watch({String? org}) => _whileStarting(
    org == null ? _feeds.watch() : _feeds.watch(_reader(org)),
    (list) => list.open.any((task) => task.start != null),
  );

  /// [lists], read again every [_again] while one of them is [starting].
  Stream<T> _whileStarting<T>(Stream<T> lists, bool Function(T) starting) {
    final controller = StreamController<T>.broadcast();
    StreamSubscription<T>? from;
    Timer? again;
    controller
      ..onListen = () {
        from = lists.listen((list) {
          if (!starting(list)) {
            again?.cancel();
            again = null;
          } else {
            again ??= Timer.periodic(_again, (_) => unawaited(refresh()));
          }
          controller.add(list);
        }, onError: controller.addError);
      }
      ..onCancel = () {
        again?.cancel();
        again = null;
        unawaited(from?.cancel());
      };
    return controller.stream;
  }

  @override
  Future<void> more({bool done = false}) =>
      _feeds.more((list) => done ? list.moreDone : list.moreOpen, other: done);

  @override
  Future<void> refresh() => _feeds.refresh();

  Future<String> _me() async {
    final body = await ask(_call, 'GET', apiPath(['me']));
    return text(body['grn']) ?? (throw const ApiRefused(0));
  }

  Future<TaskList> _list(
    String me,
    String? org,
    int pages,
    int donePages,
  ) async {
    try {
      final [first, done] = await Future.wait([
        _pages(me, org, pages, done: false),
        donePages == 0
            ? Future<_Tasks?>.value()
            : _pages(me, org, donePages, done: true),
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
      if (refused.reason == tasksMoving) {
        return const TaskList(
          open: [],
          done: [],
          openCount: 0,
          doneCount: 0,
          gaps: Gaps(allMoving: true),
        );
      }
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

  Future<_Tasks> _pages(
    String me,
    String? org,
    int pages, {
    required bool done,
  }) async {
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
          {'org': ?org, if (done) 'done': 'true', 'pageToken': ?token},
        ),
      );
      if (read == 0) {
        counts = body['counts'];
        gaps = await readGaps(_call, body['orgs']);
      }
      for (final task in objects(body['tasks'])) {
        final summary = _summary(task, me);
        // A garam that does not read `org` answers for every one.
        if (summary != null && (org == null || summary.org == org)) {
          tasks.add(summary);
        }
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

  static TaskStart? _start(Object? said) {
    if (said case {'state': final String state}) {
      return TaskStart(
        state,
        reason: text(said['reason']),
        since: time(said['since']),
        until: time(said['until']),
      );
    }
    return null;
  }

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
      start: _start(task['start']),
      inTurn:
          assignee is Map &&
          assignee['id'] == me &&
          stage != TaskStage.done &&
          (task['status'] != 'review' || stage == TaskStage.yours),
    );
  }

  @override
  Stream<TaskQuestion> question(TaskKey task) =>
      _watchOne(task, 'question', () => _question(task));

  @override
  Stream<OpenTask> open(TaskKey task) => _watchOne(
    task,
    'task',
    () => _open(task),
    starting: (open) => open.start != null,
  );

  /// [read] now and again after each change made to [task] here.
  Stream<T> _watchOne<T>(
    TaskKey task,
    String what,
    Future<T> Function() read, {
    bool Function(T)? starting,
  }) {
    final controller = StreamController<T>();
    var asked = 0;
    Timer? again;
    Future<void> load() async {
      final mine = ++asked;
      try {
        final found = await read();
        if (mine == asked && !controller.isClosed) {
          if (starting?.call(found) ?? false) {
            again ??= Timer.periodic(_again, (_) => unawaited(load()));
          } else {
            again?.cancel();
            again = null;
          }
          controller.add(found);
        }
      } on Exception catch (error) {
        if (mine == asked && !controller.isClosed) {
          controller.addError(switch (error) {
            ApiRefused(reason: tasksMoving) => const TaskRefused(moving: true),
            ApiRefused(reason: final reason, status: 403 || 404)
                when reason != 'service.off' =>
              const TaskGone(),
            _ => const TaskRefused(),
          });
          debugPrint('$what unread: ${error.runtimeType}');
        }
      }
    }

    controller
      ..onListen = () {
        (_watched[task] ??= {}).add(load);
        unawaited(load());
      }
      ..onCancel = () {
        again?.cancel();
        _watched[task]?.remove(load);
        if (_watched[task]?.isEmpty ?? false) _watched.remove(task);
      };
    return controller.stream;
  }

  static List<String> _path(TaskKey key) => ['orgs', key.org, 'tasks', key.id];

  Future<TaskQuestion> _question(TaskKey key) async {
    final task = await ask(_call, 'GET', apiPath(_path(key)));
    final shown = await _shown(key, task);
    return _asked(shown, key, task, await _titles(key.org, task['links'])) ??
        (throw const ApiRefused(0));
  }

  Future<OpenTask> _open(TaskKey key) async {
    final task = await ask(_call, 'GET', apiPath(_path(key)));
    final title = text(task['title']);
    final stage = TaskStage.values.asNameMap()[task['stage']];
    final last = task['last'];
    final over = last is Map ? text(last['id']) : null;
    final version = task['version'];
    if (title == null || stage == null || over == null || version is! int) {
      throw const ApiRefused(0);
    }
    final moves = switch (task['moves']) {
      final List<Object?> moves => moves,
      _ => const <Object?>[],
    };
    final (me, documents) = await (_me(), _linked(key.org, task['links'])).wait;
    final question = await _shown(key, task, asker: me);
    final due = text(task['due']);
    return OpenTask(
      key: key,
      orgName: text(task['orgName']) ?? key.org,
      title: title,
      text: text(task['text']) ?? '',
      unreadable: task['unreadable'] == true,
      stage: stage,
      assignee: _person(task['assignee']),
      assigneeRef: switch (task['assignee']) {
        {'id': final String id} => id,
        _ => null,
      },
      requester: _person(task['requestedBy']),
      due: due == null ? null : DateTime.tryParse(due)?.toLocal(),
      steps: {
        for (final MapEntry(key: step, value: move) in _moves.entries)
          if (moves.contains(move)) step,
      },
      assigns: moves.contains('assign'),
      writes: task['writes'] == true,
      deletes: task['deletes'] == true,
      over: over,
      version: version,
      documents: documents,
      start: _start(task['start']),
      question: _asked(question, key, task, const [], me: me),
      asked: switch (task['requestedBy']) {
        {'id': final String id} => id == me,
        _ => false,
      },
      people: [
        for (final person in objects(task['people']))
          if (person['id'] != me)
            if ((text(person['id']), text(person['name'])) case (
              final ref?,
              final name?,
            ))
              Mentionable(
                ref,
                name,
                bot: person['bot'] == true,
                look: lookOf(person['look']),
              ),
      ],
    );
  }

  static const _moves = {
    TaskStep.take: 'take',
    TaskStep.handBack: 'return',
    TaskStep.finish: 'finish',
    TaskStep.reopen: 'reopen',
  };

  /// The question of [task] to show, null where it has none. With
  /// [asker], one they asked that is still open comes before the one
  /// answered last, so that they can take it back.
  Future<Map<String, Object?>?> _shown(
    TaskKey key,
    Map<String, Object?> task, {
    String? asker,
  }) async {
    Map<String, Object?>? answered;
    if (task['answered'] case final Map<String, Object?> last) answered = last;
    final open = switch (task['questions']) {
      final int count => count,
      _ => 0,
    };
    if (open == 0 && answered != null) return answered;
    Map<String, Object?>? shown;
    Map<String, Object?>? own;
    Map<String, Object?>? other;
    String? token;
    do {
      final body = await ask(
        _call,
        'GET',
        apiPath([..._path(key), 'questions'], {'pageToken': ?token}),
      );
      for (final question in objects(body['questions'])) {
        other = question;
        if (asker != null && _unanswered(question) && _by(question) == asker) {
          own ??= question;
        }
        if (question['yours'] == true) {
          shown = question;
          break;
        }
      }
      token = text(body['nextPageToken']);
    } while (shown == null && token != null);
    return shown ?? own ?? answered ?? other;
  }

  static bool _unanswered(Map<String, Object?> question) =>
      question['answer'] == null && question['withdrawnAt'] == null;

  static Object? _by(Map<String, Object?> question) => switch (question['by']) {
    {'id': final Object? id} => id,
    _ => null,
  };

  /// What taking [question] back does, null where [me] did not ask it or
  /// it is not open.
  static Withdrawal? _withdrawal(
    Map<String, Object?> question,
    Map<String, Object?> task,
    String me,
  ) {
    if (!_unanswered(question) || _by(question) != me) return null;
    final assignee = task['assignee'];
    final resumes = assignee is Map && assignee['id'] == me;
    final answerer = resumes ? task['next'] ?? task['requestedBy'] : assignee;
    return Withdrawal(answerer: _person(answerer).name, resumes: resumes);
  }

  static TaskQuestion? _asked(
    Map<String, Object?>? shown,
    TaskKey key,
    Map<String, Object?> task,
    List<String> documents, {
    String? me,
  }) {
    final id = text(shown?['id']);
    final at = time(shown?['at']);
    final said = text(shown?['text']);
    if (shown == null || id == null || at == null || said == null) return null;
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
      documents: documents,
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
      withdrawal: me == null ? null : _withdrawal(shown, task, me),
    );
  }

  /// The documents a task links, each with its title where the person
  /// can read it.
  Future<List<TaskLinked>> _linked(String org, Object? links) {
    Future<TaskLinked> linked(String link, String page) async {
      try {
        final body = await ask(
          _call,
          'GET',
          apiPath(['orgs', org, 'cowork', 'pages', page]),
        );
        return TaskLinked(link, text(body['title']));
      } on Exception catch (error) {
        debugPrint('title unread: ${error.runtimeType}');
        return TaskLinked(link, null);
      }
    }

    final prefix = 'grn:$org/iam/document/';
    return Future.wait([
      if (links is List)
        for (final link in links.whereType<String>())
          if (link.startsWith(prefix))
            linked(link, link.substring(prefix.length).split('#').first),
    ]);
  }

  Future<List<String>> _titles(String org, Object? links) async => [
    for (final linked in await _linked(org, links)) ?linked.title,
  ];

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
    final active = [
      for (final bot in objects(bots['bots']))
        if (bot['state'] == 'active') bot,
    ];
    final placed = await clusterBots(_call, org, active.map((b) => b['grn']));
    return TaskChoices(
      assignees: [
        for (final member in objects(members['items']))
          if (member['suspendedAt'] == null)
            if ((text(member['userGrn']), text(member['nickname'])) case (
              final grn?,
              final name?,
            ))
              TaskAssignee(grn, TaskPerson(name), me: grn == me),
        for (final bot in [...active, ...placed])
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
  Future<TaskShare?> create(String org, NewTask task) => _kept(() async {
    final due = task.due;
    final made = await ask(_call, 'POST', apiPath(['orgs', org, 'tasks']), {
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
      if (due != null) 'due': _day(due),
      if (task.links.isNotEmpty) 'links': task.links,
    });
    unawaited(_feeds.refresh());
    return _toShare((org: org, id: task.id), made);
  }, linked: task.links.isNotEmpty);

  /// What of the answer to a request that gave or linked can be shared
  /// with the assignee, each page by its title. Null where nothing can.
  Future<TaskShare?> _toShare(TaskKey key, Map<String, Object?> task) async {
    final assignee = task['assignee'];
    if (assignee is! Map) return null;
    final ref = text(assignee['id']);
    if (ref == null) return null;
    final linked = await _linked(key.org, [
      for (final page in objects(task['unshared']))
        if (page['mayShare'] == true) page['link'],
    ]);
    final documents = [
      for (final document in linked)
        if (document.title case final title?)
          TaskDocument(document.link, title),
    ];
    if (documents.isEmpty) return null;
    return TaskShare(
      task: key,
      assignee: ref,
      name: text(assignee['name']) ?? '',
      documents: documents,
    );
  }

  @override
  Future<void> share(TaskShare asked, String link) => _kept(() async {
    final org = asked.task.org;
    // It is not shared with someone the task has left since.
    final task = await ask(_call, 'GET', apiPath(_path(asked.task)));
    if (task['assignee'] case {'id': final id} when id == asked.assignee) {
      final page = link.split('/').last.split('#').first;
      final path = apiPath(['orgs', org, 'cowork', 'nodes', page, 'sharing']);
      final now = objects((await ask(_call, 'GET', path))['shares']).toList();
      final theirs = now
          .where((share) => share['recipient'] == asked.assignee)
          .firstOrNull;
      if (theirs?['role'] == 'edit' || theirs?['role'] == 'manage') return;
      // The list is the whole of who the page is shared with, so each
      // one keeps the role and the reach they have. A share of theirs
      // is raised as far as it reaches; a new one is of the page alone.
      await ask(_call, 'PUT', path, {
        'shares': [
          for (final share in now)
            if (share['recipient'] != asked.assignee)
              {
                'recipient': share['recipient'],
                'role': share['role'],
                if (share['pageOnly'] == true) 'pageOnly': true,
              },
          {
            'recipient': asked.assignee,
            'role': 'edit',
            if (theirs == null || theirs['pageOnly'] == true) 'pageOnly': true,
          },
        ],
      });
      return;
    }
    throw const TaskRefused(reassigned: true);
  }, linked: true);

  @override
  Future<void> answer(
    TaskKey task,
    String questionId, {
    int? button,
    String? words,
  }) => _changing(
    task,
    'POST',
    apiPath([..._path(task), 'questions', questionId, 'answer']),
    {'button': ?button, 'words': ?words},
  );

  @override
  Future<void> step(OpenTask task, TaskStep step, {String? note}) => _changing(
    task.key,
    'POST',
    apiPath([..._path(task.key), 'moves']),
    {'move': _moves[step], 'over': task.over, 'note': ?note},
  );

  @override
  Future<TaskShare?> assign(OpenTask task, String assignee) async => _toShare(
    task.key,
    await _changing(task.key, 'POST', apiPath([..._path(task.key), 'moves']), {
      'move': 'assign',
      'over': task.over,
      'to': assignee,
    }),
  );

  @override
  Future<void> write(OpenTask task, {String? title, String? text}) => _changing(
    task.key,
    'PATCH',
    apiPath(_path(task.key)),
    {'version': task.version, 'title': ?title, 'text': ?text},
  );

  @override
  Future<void> withdraw(OpenTask task, String questionId) => _changing(
    task.key,
    'DELETE',
    apiPath([..._path(task.key), 'questions', questionId]),
  );

  @override
  Future<void> setDue(OpenTask task, DateTime? due) => _changing(
    task.key,
    'PATCH',
    apiPath(_path(task.key)),
    {'version': task.version, 'due': due == null ? '' : _day(due)},
  );

  @override
  Future<TaskShare?> link(
    OpenTask task,
    String link, {
    required bool on,
  }) async {
    final changed = await _changing(
      task.key,
      on ? 'POST' : 'DELETE',
      apiPath([
        ..._path(task.key),
        'links',
      ], on ? null : {'link': link, 'version': '${task.version}'}),
      on ? {'link': link, 'version': task.version} : null,
      // A 404 may be the document, not the organization.
      on,
    );
    return on ? _toShare(task.key, changed) : null;
  }

  @override
  Future<void> delete(OpenTask task) =>
      _changing(task.key, 'DELETE', apiPath(_path(task.key)));

  /// One change to [task], after which what is watched of it is read
  /// again, whatever came of it: it may have been kept, or the task
  /// changed by someone else.
  Future<Map<String, Object?>> _changing(
    TaskKey task,
    String method,
    Uri path, [
    Map<String, Object?>? body,
    bool linked = false,
  ]) async {
    try {
      return await _kept(() => ask(_call, method, path, body), linked: linked);
    } finally {
      // A task deleted has nothing left to read.
      if (!(method == 'DELETE' && path.pathSegments.last == task.id)) {
        for (final load in [...?_watched[task]]) {
          unawaited(load());
        }
      }
      unawaited(_feeds.refresh());
    }
  }

  static String _day(DateTime day) {
    String two(int n) => '$n'.padLeft(2, '0');
    return '${day.year}-${two(day.month)}-${two(day.day)}';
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
      throw TaskRefused(
        notHere: refused.status == 404 && !linked,
        changed: refused.status == 409,
        moving: refused.reason == tasksMoving,
      );
    }
  }
}

typedef _Tasks = ({
  List<TaskSummary> tasks,
  Object? counts,
  Gaps gaps,
  bool more,
});
