import 'dart:async';

import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/host_port.dart';

/// The moment the demo data is read at.
final demoNow = DateTime(2026, 12, 27, 14, 41);

/// In every id made here, so a build holding this file can be told apart
/// by its bytes (Makefile, check-android).
const demoMarker = 'garam-demo-data';

/// A made-up PC for development, tests and screenshots. It lives outside
/// A made-up PC for development, tests and screenshots. It lives outside
/// lib/, so no release build holds it.
class FakeHost implements HostPort {
  FakeHost({this.pcOn = true});

  /// Whether the demo PC answers; words written to it off stay held.
  final bool pcOn;

  final _entries = <String, List<ChatEntry>>{};
  final _changes = StreamController<String>.broadcast();
  var _words = 0;

  @override
  Stream<ChatList> watchChats() => Stream.value(HostChats(demoChats));

  @override
  Stream<Chat> watchChat(String chatId) {
    late final StreamController<Chat> out;
    StreamSubscription<String>? changes;
    out = StreamController(
      onListen: () {
        out.add(_read(chatId));
        changes = _changes.stream
            .where((id) => id == chatId)
            .listen((_) => out.add(_read(chatId)));
      },
      onCancel: () => changes?.cancel(),
    );
    return out.stream;
  }

  Chat _read(String chatId) {
    final row = demoChats.firstWhere((chat) => chat.id == chatId);
    return Chat(
      botName: row.botName,
      look: row.look,
      state: row.state,
      space: row.space,
      pc: '샘의 PC',
      pcOn: pcOn,
      entries: List.unmodifiable(_of(chatId)),
    );
  }

  List<ChatEntry> _of(String chatId) =>
      _entries.putIfAbsent(chatId, () => [...demoEntries]);

  void _change(String chatId, ChatEntry entry) {
    final entries = _of(chatId);
    final at = entries.indexWhere((e) => e.id == entry.id);
    at < 0 ? entries.add(entry) : entries[at] = entry;
    _changes.add(chatId);
  }

  @override
  Future<void> send(String chatId, String text) async {
    final id = '$demoMarker words ${_words++}';
    _change(
      chatId,
      OwnerWords(id, text, delivery: pcOn ? Delivery.sending : Delivery.held),
    );
    if (pcOn) unawaited(_answer(chatId, id, text));
  }

  /// Receives the words, then writes a reply piece by piece.
  Future<void> _answer(String chatId, String id, String text) async {
    const step = Duration(milliseconds: 80);
    await Future<void>.delayed(step);
    _change(chatId, OwnerWords(id, text));
    var reply = '';
    for (final piece in _reply.split(' ')) {
      await Future<void>.delayed(step);
      reply = reply.isEmpty ? piece : '$reply $piece';
      _change(chatId, BotReply('$id reply', reply, at: demoNow, writing: true));
    }
    _change(chatId, BotReply('$id reply', reply, at: demoNow));
  }

  @override
  Future<void> takeBack(String chatId, String wordsId) async =>
      _deliver(chatId, wordsId, Delivery.takenBack);

  @override
  Future<void> sendAgain(String chatId, String wordsId) async =>
      _deliver(chatId, wordsId, pcOn ? Delivery.received : Delivery.held);

  void _deliver(String chatId, String wordsId, Delivery delivery) {
    final words = _of(chatId).firstWhere((e) => e.id == wordsId) as OwnerWords;
    _change(chatId, OwnerWords(wordsId, words.text, delivery: delivery));
  }
}

const _reply =
    '네, **2분 간격**으로 넣겠습니다.\n\n- 세 번까지 다시 시도합니다.\n'
    '- 그래도 실패하면 알립니다.';

/// The talk of the approved drawing of a chat.
final demoEntries = <ChatEntry>[
  const OwnerWords('$demoMarker 1', '어제 결제 실패가 왜 늘었어?'),
  BotReply(
    '$demoMarker 2',
    '결제사가 새벽 2시부터 40분 동안 점검했어요. 그때 들어온 결제 312건 가운데 '
        '287건이 실패했습니다.',
    at: _today(14, 29),
  ),
  const OwnerWords('$demoMarker 3', '2분으로 해 줘.'),
  BotReply(
    '$demoMarker 4',
    '2분으로 바꿨어요. 시험 42개도 모두 통과했습니다.',
    at: _today(14, 33),
  ),
];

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
