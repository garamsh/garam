import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/messages/messages_port.dart';

import 'fake_host.dart';

const _park = '$demoMarker park';

Recipient _person(String id, String name, [String orgName = '세움']) => Recipient(
  org: demoMarker,
  orgName: orgName,
  id: id,
  bot: false,
  name: name,
);

Recipient _bot(
  String name,
  BotColor color,
  BotHeadwear head, {
  bool mine = false,
}) => Recipient(
  org: demoMarker,
  orgName: '세움',
  id: '$demoMarker $name',
  bot: true,
  name: name,
  look: BotLook(color, head: head),
  mine: mine,
);

/// The messages of the approved drawing.
class FakeMessages implements MessagesPort {
  final _sent = <DirectMessage>[];

  @override
  Future<bool?> reachable() async => true;

  @override
  Future<String?> myName() async => '샘';

  @override
  Future<RecipientPage> recipients(String query, {String? pageToken}) async {
    final all = [
      _person(_park, '박서연'),
      _bot('카이', BotColor.teal, BotHeadwear.antenna),
      _person('$demoMarker yuna', '최유나', '미루 스튜디오'),
      _person('$demoMarker jimin', '이지민'),
      _bot('로아', BotColor.lime, BotHeadwear.cap, mine: true),
      _person('$demoMarker dohyun', '김도현'),
      _bot('이안', BotColor.rose, BotHeadwear.beanie),
      _bot('진', BotColor.indigo, BotHeadwear.headset),
    ];
    return RecipientPage(
      organizations: 2,
      recipients: [
        for (final one in all)
          if (one.name.contains(query)) one,
      ],
    );
  }

  @override
  Future<Talk> talk(String org, String other, {String? older}) async => Talk(
    canSend: true,
    other: const Counterpart(id: _park, bot: false, name: '박서연'),
    messages: [
      DirectMessage(
        id: 'm1',
        from: '$demoMarker me',
        body: '이번 주 매장 점검은 누가 가나요?',
        at: DateTime(demoNow.year, demoNow.month, demoNow.day - 1, 16, 48),
      ),
      DirectMessage(
        id: 'm2',
        from: _park,
        body:
            '금요일 매장 점검은 제가 갑니다. 오전 10시에 성수점, 오후 2시에 '
            '연남점을 봅니다.\n\n따로 볼 것이 있으면 목요일까지 알려 주세요.',
        at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, 5),
      ),
      ..._sent,
    ],
  );

  @override
  Future<DirectMessage> send(
    String org, {
    required String to,
    required String requestId,
    required String body,
  }) async {
    final message = DirectMessage(
      id: requestId,
      from: '$demoMarker me',
      body: body,
      at: demoNow,
    );
    _sent.add(message);
    return message;
  }
}
