import 'dart:async';

import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/host_port.dart' show BotState, Organization;
import 'package:garam_mobile/tasks/tasks_port.dart';

import 'fake_host.dart';

/// The tasks of the approved drawing.
class FakeTasks implements TasksPort {
  FakeTasks([this.list, TaskQuestion? question])
    : _question = question ?? demoTaskQuestion;

  final TaskList? list;
  TaskQuestion _question;
  final _changes = StreamController<TaskQuestion>.broadcast();

  /// Every answer given, as the port took it.
  final answers = <(TaskKey, String, int?, String?)>[];

  /// Set to make the next read of a question fail.
  Object? unread;

  /// Every task made, with the organization it went to.
  final made = <(String, NewTask)>[];

  /// Set to make the next one fail.
  Object? unmade;

  /// Set to make the next read of the choices fail.
  Object? unchosen;

  List<TaskOrg> organizations = const [TaskOrg(slug: demoMarker, name: '세움')];

  @override
  Future<List<TaskOrg>> orgs() async => organizations;

  @override
  Future<TaskChoices> choices(String org) async {
    final error = unchosen;
    if (error != null) {
      unchosen = null;
      throw error;
    }
    return demoTaskChoices;
  }

  @override
  Future<TaskShare?> create(String org, NewTask task) async {
    final error = unmade;
    if (error != null) {
      unmade = null;
      made.add((org, task));
      throw error;
    }
    made.add((org, task));
    return unshared;
  }

  /// What giving, linking or making answers as not read by the assignee.
  TaskShare? unshared;

  /// Every page shared, and set to make the next one fail.
  final sharedPages = <String>[];
  Object? unshares;

  /// Set to make the next answer fail.
  Object? refuses;

  @override
  Stream<TaskList> watch({String? org}) {
    final all = list ?? demoTasks;
    if (org == null) return Stream.value(all);
    final open = [
      for (final task in all.open)
        if (task.org == org) task,
    ];
    final done = [
      for (final task in all.done)
        if (task.org == org) task,
    ];
    return Stream.value(
      TaskList(
        open: open,
        done: done,
        openCount: open.length,
        doneCount: done.length,
      ),
    );
  }

  /// Which side was read further.
  final further = <bool>[];

  @override
  Future<void> more({bool done = false}) async => further.add(done);

  @override
  Future<void> refresh() async {}

  @override
  Stream<TaskQuestion> question(TaskKey task) async* {
    final error = unread;
    if (error != null) {
      unread = null;
      throw error;
    }
    yield _question;
    yield* _changes.stream;
  }

  @override
  Future<void> answer(
    TaskKey task,
    String questionId, {
    int? button,
    String? words,
  }) async {
    final error = refuses;
    if (error != null) {
      refuses = null;
      throw error;
    }
    answers.add((task, questionId, button, words));
    replace(
      answeredDemoQuestion(words ?? _question.buttons[button!].label, by: '샘'),
    );
  }

  /// The task [open] answers, in place of the drawing's.
  OpenTask? shown;

  /// What reading a task fails with.
  Object? unopened;

  /// Set to keep a step of a task unanswered until it completes.
  Completer<void>? held;

  /// Set to make the next change to a task fail.
  Object? unchanged;

  /// Every change asked for: what, and with what.
  final changes = <(String, Object?)>[];
  final _opened = StreamController<OpenTask>.broadcast();

  @override
  Stream<OpenTask> open(TaskKey task) async* {
    final error = unopened;
    if (error != null) {
      unopened = null;
      throw error;
    }
    yield shown ??= demoOpenTask(task);
    yield* _opened.stream;
  }

  void _change(String what, Object? with_) {
    changes.add((what, with_));
    final error = unchanged;
    if (error != null) {
      unchanged = null;
      throw error;
    }
  }

  /// A later read of the open task fails.
  void fail(Object error) => _opened.addError(error);

  /// As a change or another person leaves it.
  void show(OpenTask task) => _opened.add(shown = task);

  @override
  Future<void> step(OpenTask task, TaskStep step, {String? note}) async {
    await held?.future;
    _change('step', (step, note));
  }

  @override
  Future<TaskShare?> assign(OpenTask task, String assignee) async {
    _change('assign', assignee);
    return unshared;
  }

  @override
  Future<void> write(OpenTask task, {String? title, String? text}) async =>
      _change('write', (title, text));

  @override
  Future<void> withdraw(OpenTask task, String questionId) async =>
      _change('withdraw', questionId);

  @override
  Future<void> share(TaskShare asked, String link) async {
    final error = unshares;
    if (error != null && sharedPages.isNotEmpty) {
      unshares = null;
      throw error;
    }
    sharedPages.add(link);
  }

  @override
  Future<void> setDue(OpenTask task, DateTime? due) async =>
      _change('due', due);

  @override
  Future<TaskShare?> link(
    OpenTask task,
    String link, {
    required bool on,
  }) async {
    _change('link', (link, on));
    return on ? unshared : null;
  }

  @override
  Future<void> delete(OpenTask task) async => _change('delete', task.key);

  /// As another device or person changes it.
  void replace(TaskQuestion question) {
    _question = question;
    _changes.add(question);
  }
}

/// The question of the approved drawing.
final demoTaskQuestion = _retryQuestion(yours: true);

/// The same once it has an answer.
TaskQuestion answeredDemoQuestion(String said, {required String by}) =>
    _retryQuestion(
      answered: TaskAnswered(
        said: said,
        by: by,
        at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, 33),
      ),
    );

TaskQuestion _retryQuestion({bool yours = false, TaskAnswered? answered}) =>
    TaskQuestion(
      id: '$demoMarker retry question',
      by: _jin,
      byState: BotState.idle,
      space: const Organization('세움 개발팀'),
      at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, 31),
      text: '재시도 간격을 2분으로 할까요?',
      outside: false,
      buttons: const [
        TaskButton('2분으로', kind: ButtonKind.primary),
        TaskButton('30초로'),
      ],
      documents: const ['결제 실패 기록', '결제사 점검 안내'],
      yours: yours,
      answered: answered,
    );

const _kai = TaskPerson(
  '카이',
  look: BotLook(BotColor.teal, head: BotHeadwear.antenna),
);
const _sam = TaskPerson('샘');

/// The tasks of the drawing of one task, by the title in their ID. Any
/// other ID is the first of them.
OpenTask demoOpenTask(TaskKey key) {
  DateTime day(int by) =>
      DateTime(demoNow.year, demoNow.month, demoNow.day + by);
  OpenTask task({
    required String title,
    required String text,
    required TaskStage stage,
    required TaskPerson assignee,
    TaskPerson requester = _sam,
    DateTime? due,
    Set<TaskStep> steps = const {TaskStep.finish},
    List<String> documents = const [],
    TaskQuestion? question,
  }) => OpenTask(
    key: key,
    orgName: '세움',
    title: title,
    text: text,
    stage: stage,
    assignee: assignee,
    requester: requester,
    due: due,
    steps: steps,
    assigns: true,
    writes: true,
    deletes: true,
    over: '$demoMarker move',
    version: 1,
    documents: [
      for (final each in documents) TaskLinked('$demoMarker $each', each),
    ],
    question: question,
  );
  return switch (key.id) {
    final id when id.endsWith('결제 재시도 간격 정하기') => task(
      title: '결제 재시도 간격 정하기',
      text:
          '결제사 점검이 끝나면 실패한 결제를 자동으로 다시 시도하게 해 주세요. '
          '세 번 실패하면 멈추고 알려 주세요.',
      stage: TaskStage.yours,
      assignee: _jin,
      due: day(0),
      documents: ['결제 실패 기록', '결제사 점검 안내'],
      question: TaskQuestion(
        id: demoTaskQuestion.id,
        by: _jin,
        space: demoTaskQuestion.space,
        at: demoTaskQuestion.at,
        text:
            '재시도 간격을 2분으로 할까요? '
            '결제사가 복구된 뒤라 성공할 가능성이 더 높습니다.',
        outside: false,
        buttons: demoTaskQuestion.buttons,
        yours: true,
      ),
    ),
    final id when id.endsWith('고객 문의 정리') => task(
      title: '고객 문의 정리',
      text: '이번 주에 들어온 문의를 종류별로 나눠 주세요.',
      stage: TaskStage.done,
      assignee: _kai,
      due: day(-1),
      steps: {TaskStep.reopen},
      documents: ['12월 고객 문의'],
      question: TaskQuestion(
        id: '$demoMarker inquiry',
        by: _kai,
        space: demoTaskQuestion.space,
        at: day(-1),
        text: '반품 문의를 배송 문의와 따로 나눌까요?',
        outside: false,
        answered: TaskAnswered(said: '따로 나눠요', by: '샘', at: day(-1)),
      ),
    ),
    final id when id.endsWith('1월 행사 포스터 확인') => task(
      title: '1월 행사 포스터 확인',
      text: '행사 첫날과 매장 주소가 맞는지 봐 주세요.',
      stage: TaskStage.yours,
      assignee: _sam,
      requester: const TaskPerson('이지민'),
      due: DateTime(2027, 1, 5),
      steps: {TaskStep.take, TaskStep.handBack, TaskStep.finish},
      documents: ['1월 매장 행사 안내'],
    ),
    _ => task(
      title: '신제품 소개 글 확인',
      text: '사양표와 다른 곳이 있으면 고쳐 주세요.',
      stage: TaskStage.doing,
      assignee: _loa,
      due: DateTime(2027, 1, 4),
      documents: ['신제품 소개 글', '사양표 2027'],
    ),
  };
}

const _jin = TaskPerson(
  '진',
  look: BotLook(BotColor.indigo, head: BotHeadwear.headset),
);
const _loa = TaskPerson(
  '로아',
  look: BotLook(BotColor.lime, head: BotHeadwear.cap),
);

const demoTaskChoices = TaskChoices(
  assignees: [
    TaskAssignee('$demoMarker me', TaskPerson('샘'), me: true),
    TaskAssignee('$demoMarker loa', _loa),
    TaskAssignee('$demoMarker jin', _jin),
    TaskAssignee(
      '$demoMarker kai',
      TaskPerson('카이', look: BotLook(BotColor.teal, head: BotHeadwear.antenna)),
    ),
    TaskAssignee('$demoMarker jimin', TaskPerson('이지민')),
    TaskAssignee('$demoMarker seoyeon', TaskPerson('박서연')),
  ],
  documents: [
    TaskDocument('$demoMarker holidays', '휴무 일정'),
    TaskDocument('$demoMarker failures', '결제 실패 기록'),
  ],
);

TaskSummary _task(
  String title,
  TaskPerson who,
  TaskStage stage,
  int hour,
  int minute, {
  int daysAgo = 0,
  bool asks = false,
}) => TaskSummary(
  org: demoMarker,
  id: '$demoMarker $title',
  title: title,
  who: who,
  stage: stage,
  asks: asks,
  requester: const TaskPerson('샘'),
  orgName: '세움',
  at: DateTime(
    demoNow.year,
    demoNow.month,
    demoNow.day - daysAgo,
    hour,
    minute,
  ),
);

final demoTasks = TaskList(
  openCount: 9,
  doneCount: 24,
  open: [
    _task('결제 재시도 간격 정하기', _jin, TaskStage.yours, 14, 31, asks: true),
    _task('신제품 소개 글 확인', _loa, TaskStage.doing, 13, 5),
    _task('결제 화면 문구 고치기', _jin, TaskStage.doing, 14, 28),
    _task('환불 기록 모으기', _jin, TaskStage.doing, 14, 25),
    _task('매장 사진 두 장 더 고르기', const TaskPerson('박서연'), TaskStage.doing, 11, 40),
    _task('공급 계약서 검토', const TaskPerson('이지민'), TaskStage.waiting, 10, 12),
    _task(
      '채용 공고 초안 다듬기',
      const TaskPerson('나하린'),
      TaskStage.waiting,
      9,
      0,
      daysAgo: 2,
    ),
    _task(
      '단가표 2027 확인',
      const TaskPerson('김도현'),
      TaskStage.delivered,
      9,
      0,
      daysAgo: 1,
    ),
    _task('온보딩 문구 고르기', const TaskPerson('샘'), TaskStage.delivered, 13, 40),
  ],
  done: [
    _task('주간 보고 모으기', _jin, TaskStage.done, 17, 20, daysAgo: 1),
    _task('안내 메일 보내기', const TaskPerson('이지민'), TaskStage.done, 11, 5),
  ],
);
