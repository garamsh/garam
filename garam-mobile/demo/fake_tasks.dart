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
  Future<void> create(String org, NewTask task) async {
    final error = unmade;
    if (error != null) {
      unmade = null;
      made.add((org, task));
      throw error;
    }
    made.add((org, task));
  }

  /// Set to make the next answer fail.
  Object? refuses;

  @override
  Stream<TaskList> watch() => Stream.value(list ?? demoTasks);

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
