import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/host_port.dart';

/// The moment the demo data is read at.
final demoNow = DateTime(2026, 12, 27, 14, 41);

/// In every id made here, so a build holding this file can be told apart
/// by its bytes (Makefile, check-android).
const demoMarker = 'garam-demo-data';

/// A made-up PC for development, tests and screenshots. It lives outside
/// lib/, so no release build holds it.
class FakeHost implements HostPort {
  const FakeHost();

  @override
  Stream<ChatList> watchChats() => Stream.value(HostChats(demoChats));
}

ChatSummary _chat(
  String name,
  BotColor color,
  BotHeadwear head,
  BotState state,
  Latest latest,
  DateTime at, [
  Space space = const Organization('가람'),
]) => ChatSummary(
  id: '$demoMarker $name ${at.toIso8601String()}',
  botName: name,
  look: BotLook(color, head: head),
  state: state,
  space: space,
  latest: latest,
  at: at,
);

DateTime _today(int hour, int minute) =>
    DateTime(demoNow.year, demoNow.month, demoNow.day, hour, minute);

/// The rows of the approved drawing of the chat list.
final demoChats = [
  _chat(
    '로아',
    BotColor.lime,
    BotHeadwear.cap,
    BotState.idle,
    const LatestMessage('내일 회의 자료 초안을 올려 뒀어요.'),
    _today(14, 40),
  ),
  _chat(
    '진',
    BotColor.indigo,
    BotHeadwear.headset,
    BotState.working,
    const OpenQuestion('재시도 간격을 정해 주세요'),
    _today(14, 31),
  ),
  _chat(
    '카이',
    BotColor.teal,
    BotHeadwear.antenna,
    BotState.working,
    const LatestMessage('첫 화면 시안 두 장을 올렸어요.'),
    _today(12, 5),
  ),
  _chat(
    '미나',
    BotColor.orange,
    BotHeadwear.beanie,
    BotState.idle,
    const LatestMessage('서버 점검이 끝났어요. 이상 없습니다.'),
    _today(11, 48),
  ),
  _chat(
    '하루',
    BotColor.rose,
    BotHeadwear.hardhat,
    BotState.idle,
    const LatestMessage('지난주 문의 48건을 정리했어요.'),
    _today(10, 20),
  ),
  _chat(
    '카이',
    BotColor.teal,
    BotHeadwear.antenna,
    BotState.off,
    const LatestMessage('12월 견적서 초안을 보냈어요.'),
    DateTime(2026, 12, 26, 18),
  ),
  _chat(
    '나리',
    BotColor.teal,
    BotHeadwear.headset,
    BotState.idle,
    const LatestMessage('읽을 글 다섯 편을 골라 뒀어요.'),
    DateTime(2026, 12, 26, 9),
  ),
];
