import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';

import 'fake_host.dart';

/// The Inbox of the approved drawing.
class FakeInbox implements InboxPort {
  FakeInbox([this.list]);

  final InboxList? list;

  /// Every row marked read.
  final marked = <String>[];

  @override
  Stream<InboxList> watch() => Stream.value(list ?? demoInbox);

  @override
  Future<void> more() async {}

  @override
  Future<void> refresh() async {}

  @override
  Future<void> markRead(List<String> ids) async => marked.addAll(ids);
}

InboxRow _row(
  String title,
  InboxWhat what,
  InboxSender from,
  int hour,
  int minute, {
  String? orgName,
  bool turn = false,
  String kind = 'document',
  String place = '',
}) => InboxRow(
  id: '$demoMarker $title',
  link: 'grn:$demoMarker/iam/$kind/$title$place',
  at: DateTime(demoNow.year, demoNow.month, demoNow.day, hour, minute),
  what: what,
  title: title,
  from: from,
  org: orgName == null ? null : demoMarker,
  orgName: orgName,
  turn: turn,
);

const _jimin = InboxSender('$demoMarker jimin', '이지민');

final demoInbox = InboxList(
  yours: 3,
  rows: [
    _row(
      '금요일 회의를 3시로 옮길까요?',
      InboxWhat.question,
      const InboxSender(
        '$demoMarker loa',
        '로아',
        bot: true,
        look: BotLook(BotColor.lime, head: BotHeadwear.cap),
      ),
      14,
      20,
      turn: true,
      kind: 'bot',
    ),
    _row(
      'Google 캘린더 일정 수정',
      InboxWhat.permission,
      const InboxSender(
        '$demoMarker ian',
        '이안',
        bot: true,
        look: BotLook(BotColor.rose, head: BotHeadwear.beanie),
      ),
      13,
      52,
      orgName: '세움',
      turn: true,
      kind: 'bot',
    ),
    _row(
      '온보딩 문구 고르기',
      InboxWhat.assign,
      _jimin,
      13,
      40,
      orgName: '세움',
      turn: true,
      kind: 'task',
    ),
    _row(
      '1월 매장 행사 안내',
      InboxWhat.mention,
      _jimin,
      14,
      25,
      orgName: '세움',
      place: '#comment=$demoMarker c1',
    ),
    _row(
      '1월 촬영 날짜가 정해졌습니다',
      InboxWhat.mail,
      const InboxSender('$demoMarker yuna', '최유나'),
      14,
      5,
      orgName: '한빛 디자인',
      kind: 'bot',
    ),
    _row(
      '고객 문의 정리',
      InboxWhat.finish,
      const InboxSender(
        '$demoMarker kai',
        '카이',
        bot: true,
        look: BotLook(BotColor.teal, head: BotHeadwear.antenna),
      ),
      12,
      5,
      orgName: '세움',
      kind: 'task',
    ),
  ],
);
