import 'package:garam_mobile/comments/comments_port.dart';

import 'fake_host.dart';

/// The conversation of the approved drawing.
class FakeComments implements CommentsPort {
  FakeComments([this.talk]);

  final CommentTalk? talk;

  @override
  Future<CommentTalk> read(CommentPlace place) async => talk ?? demoTalk;

  @override
  Future<void> reply(
    CommentPlace place,
    CommentTalk talk,
    String body, {
    required String id,
  }) async {}
}

Said _said(String id, String name, int minute, String body) => Said(
  id: '$demoMarker $id',
  name: name,
  at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, minute),
  body: body,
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
