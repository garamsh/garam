import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import 'fake_host.dart';

/// The tasks of the approved drawing.
class FakeTasks implements TasksPort {
  FakeTasks([this.list]);

  final TaskList? list;

  @override
  Stream<TaskList> watch() => Stream.value(list ?? demoTasks);
}

const _jin = TaskPerson(
  '진',
  look: BotLook(BotColor.indigo, head: BotHeadwear.headset),
);
const _loa = TaskPerson(
  '로아',
  look: BotLook(BotColor.lime, head: BotHeadwear.cap),
);

TaskSummary _task(
  String title,
  TaskPerson who,
  TaskStage stage,
  int hour,
  int minute, {
  int daysAgo = 0,
}) => TaskSummary(
  id: '$demoMarker $title',
  title: title,
  who: who,
  stage: stage,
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
    _task('결제 재시도 간격 정하기', _jin, TaskStage.yours, 14, 31),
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
