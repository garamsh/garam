import 'package:garam_mobile/comments/comments_port.dart';
import 'package:garam_mobile/host/bot_look.dart';

import 'fake_host.dart';

/// The conversation of the approved drawing.
class FakeComments implements CommentsPort {
  FakeComments([this.talk]);

  final CommentTalk? talk;

  @override
  Future<CommentTalk> read(CommentPlace place) async =>
      talk ??
      // All of a task's comments, as its own screen reads them.
      (place.task && place.comment == null ? demoTaskTalk(place.id) : demoTalk);

  /// Every reply, change and deletion asked for.
  final written = <(String, Object?)>[];

  /// Set to make the next write fail.
  Exception? unwritten;

  /// Whom a reply on a page can call.
  List<Mentionable> callable = const [];

  /// The names a reply answers as not told.
  List<String> unreached = const [];

  void _write(String what, Object? with_) {
    written.add((what, with_));
    final error = unwritten;
    if (error != null) {
      unwritten = null;
      throw error;
    }
  }

  @override
  Future<List<String>> reply(
    CommentPlace place,
    CommentTalk talk,
    String body, {
    required String id,
  }) async {
    _write('reply', body);
    return unreached;
  }

  @override
  Future<void> change(CommentPlace place, String comment, String body) async =>
      _write('change', (comment, body));

  @override
  Future<void> delete(CommentPlace place, String comment) async =>
      _write('delete', comment);

  @override
  Future<List<Mentionable>> mentionable(CommentPlace place) async => callable;
}

Said _said(
  String id,
  String name,
  int minute,
  String body, {
  int hour = 14,
  BotLook? look,
}) => Said(
  id: '$demoMarker $id',
  name: name,
  at: DateTime(demoNow.year, demoNow.month, demoNow.day, hour, minute),
  body: body,
  bot: look != null,
  look: look,
);

/// The comments of the drawings of one task.
CommentTalk demoTaskTalk(String task) => CommentTalk(
  mayReply: true,
  said: switch (task) {
    final id when id.endsWith('결제 재시도 간격 정하기') => [
      _said(
        't1',
        '진',
        29,
        '실패한 건은 모두 결제사 점검 시간에 몰려 있습니다.',
        look: const BotLook(BotColor.indigo, head: BotHeadwear.headset),
      ),
      _said(
        't2',
        '이지민',
        30,
        '[@샘](person:$demoMarker) 환불 문의가 이미 두 건 들어왔어요. '
            '오늘 안에 부탁해요.',
      ),
    ],
    final id when id.endsWith('고객 문의 정리') => [
      _said(
        't3',
        '카이',
        5,
        '문의 48건을 네 종류로 나눠 문서에 정리했습니다.',
        hour: 12,
        look: const BotLook(BotColor.teal, head: BotHeadwear.antenna),
      ),
    ],
    final id when id.endsWith('1월 행사 포스터 확인') => [
      _said('t4', '이지민', 25, '첫날은 1월 10일로 바뀌었어요.'),
    ],
    _ => [
      _said(
        't5',
        '로아',
        5,
        '무게와 배터리 시간이 사양표와 달라 고치고 있습니다.',
        hour: 13,
        look: const BotLook(BotColor.lime, head: BotHeadwear.cap),
      ),
    ],
  },
);

final demoTalk = CommentTalk(
  title: '1월 매장 행사 안내',
  mayReply: true,
  said: [
    _said(
      'c1',
      '이지민',
      25,
      '[@샘](person:$demoMarker) 행사 첫날을 1월 10일로 고쳤어요. 확인 부탁해요.',
    ),
    _said(
      'c2',
      '박서연',
      40,
      '[@샘](person:$demoMarker) 포스터도 같은 날짜로 바꿨어요. 인쇄를 맡겨도 될까요?',
    ),
  ],
);
