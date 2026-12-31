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
  FakeHost({this.pcOn = true, HostHome? home, List<ChatEntry>? entries})
    : _home = home ?? demoHome,
      _opening = entries ?? demoEntries;

  /// What a chat holds when it is first read.
  final List<ChatEntry> _opening;

  HostHome _home;
  final _homeChanges = StreamController<void>.broadcast();

  /// Whether the demo PC answers; words written to it off stay held.
  final bool pcOn;

  final _entries = <String, List<ChatEntry>>{};
  final _changes = StreamController<String>.broadcast();
  var _words = 0;

  @override
  Stream<ChatList> watchChats() => Stream.value(HostChats(demoChats));

  @override
  Stream<Home> watchHome() {
    late final StreamController<Home> out;
    StreamSubscription<void>? changes;
    out = StreamController(
      onListen: () {
        out.add(_home);
        changes = _homeChanges.stream.listen((_) => out.add(_home));
      },
      onCancel: () => changes?.cancel(),
    );
    return out.stream;
  }

  /// Puts [pending] on the card, or takes what waits there away. A card
  /// that is [done] leaves the list.
  void _card(String cardId, {PendingAnswer? pending, bool done = false}) {
    _home = HostHome(
      missing: _home.missing,
      pcs: [
        for (final pc in _home.pcs)
          PcView(
            pc.name,
            on: pc.on,
            at: pc.at,
            bots: pc.bots,
            entries: [
              for (final entry in pc.entries)
                if (!done || entry.id != cardId) entry,
            ],
            entriesTotal:
                pc.entriesTotal -
                (done && pc.entries.any((e) => e.id == cardId) ? 1 : 0),
            works: pc.works,
            worksTotal: pc.worksTotal,
            pending: {
              ...pc.pending,
              if (pc.entries.any((e) => e.id == cardId)) cardId: ?pending,
            }..removeWhere((id, _) => id == cardId && pending == null),
          ),
      ],
    );
    _homeChanges.add(null);
  }

  @override
  Future<void> answer(String cardId, String digest, String pick) async {
    _card(cardId, pending: PendingAnswer(pick, waiting: !pcOn));
    if (!pcOn) return;
    unawaited(
      Future<void>.delayed(
        const Duration(milliseconds: 600),
        () => _card(cardId, done: true),
      ),
    );
  }

  @override
  Future<void> takeBackAnswer(String cardId) async => _card(cardId);

  /// The demo chats are held whole.
  @override
  Future<void> loadOlder(String chatId) async {}

  @override
  Future<void> loadRest(String chatId, String entryId) async {}

  @override
  Future<SendValue> openSend(String cardId) async {
    if (!pcOn) throw const HostRefusal(Refusal.unavailable);
    return demoSendValue;
  }

  @override
  Future<void> answerSend(
    SendValue value,
    SendButton button, {
    required bool Function() stands,
  }) async {
    if (!pcOn) throw const HostRefusal(Refusal.unavailable);
    _card(value.cardId, done: true);
  }

  @override
  Stream<List<WorkStep>> watchSteps(String chatId, String workId) =>
      Stream.value(demoSteps);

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
      _entries.putIfAbsent(chatId, () => [..._opening]);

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

const demoSteps = [
  WorkStep(
    id: '$demoMarker step 1',
    title: '결제 기록 읽기',
    state: StepStatus.done,
    command: 'grep "payment failed" logs/pay.log | wc -l',
    output: '287',
    lasted: Duration(seconds: 2),
  ),
  WorkStep(
    id: '$demoMarker step 2',
    title: '결제사 공지 확인',
    state: StepStatus.done,
    lasted: Duration(seconds: 14),
  ),
  WorkStep(
    id: '$demoMarker step 3',
    title: '시험 돌리기',
    state: StepStatus.failed,
    command: 'make test',
    output: '1 failed',
    outputCut: true,
    exitCode: 2,
    lasted: Duration(minutes: 1, seconds: 5),
  ),
  WorkStep(
    id: '$demoMarker step 4',
    title: '다시 시험 돌리기',
    state: StepStatus.running,
    nested: true,
    command: 'make test',
  ),
];

/// The talk of the approved drawing of a chat.
final demoEntries = <ChatEntry>[
  const OwnerWords('$demoMarker 1', '어제 결제 실패가 왜 늘었어?'),
  WorkLine(
    '$demoMarker work line',
    work: '$demoMarker 1',
    state: WorkState.done,
    steps: 4,
    startedAt: _today(14, 27),
    endedAt: _today(14, 27).add(const Duration(seconds: 80)),
  ),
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

const _retry = '$demoMarker question';
const _sendCard = '$demoMarker send';

final _bots = {
  for (final chat in demoChats.reversed)
    chat.botName: Bot(
      chat.botName,
      chat.look,
      const Organization('가람 개발팀'),
      state: chat.state,
    ),
};

final demoQuestion = Entry(
  _retry,
  kind: EntryKind.choose,
  botId: '진',
  chatId: demoChats[1].id,
  at: _today(14, 31),
  title: '재시도 간격을 정해 주세요',
  text:
      '30초면 고객이 화면에서 바로 결과를 봅니다. 2분이면 결제사가 복구된 '
      '뒤라 성공할 가능성이 더 높습니다.',
  digest: '$demoMarker digest 1',
  buttons: const [
    CardButton('0', title: '2분으로'),
    CardButton('1', title: '30초로'),
  ],
);

final demoSend = Entry(
  _sendCard,
  kind: EntryKind.send,
  botId: '로아',
  chatId: demoChats[0].id,
  at: _today(14, 12),
  text: '이지민에게 보내는 메시지',
  digest: '$demoMarker digest 2',
);

const demoSendValue = SendValue(
  cardId: _sendCard,
  digest: '$demoMarker digest 2',
  value: '$demoMarker value',
  recipient: '이지민',
  recipientSpace: Organization('가람'),
  text:
      '지민 님, 내일 10시 주간 회의에서 볼 자료를 보냅니다.\n\n'
      '지난주 문의는 48건이고, 그 가운데 환불 문의가 19건입니다. 결제 실패는 '
      '화요일 새벽 점검 때 몰렸습니다.\n\n'
      '숫자가 맞는지 회의 전에 한 번 봐 주세요.',
  buttons: [SendButton.allowOnce, SendButton.rejectOnce],
);

final demoTasks = [
  Entry(
    '$demoMarker task 1',
    kind: EntryKind.task,
    botId: '하루',
    at: _today(13, 40),
    title: '온보딩 문구 고르기',
    text: '온보딩 문구 고르기',
  ),
  Entry(
    '$demoMarker task 2',
    kind: EntryKind.task,
    botId: '카이',
    at: _today(11, 20),
    title: '12월 견적서 확인',
    text: '12월 견적서 확인',
  ),
];

Work _work(String bot, String name, Duration ago, [int? done, int? total]) =>
    Work(
      '$demoMarker work $name',
      botId: bot,
      chatId: demoChats.firstWhere((chat) => chat.botName == bot).id,
      name: name,
      done: done,
      total: total,
      startedAt: demoNow.subtract(ago),
    );

/// The home of the approved drawing.
final demoHome = HostHome(
  pcs: [
    PcView(
      '샘의 PC',
      at: demoNow,
      bots: _bots,
      entries: [demoQuestion, ...demoTasks],
      entriesTotal: 3,
      works: [
        _work('진', '환불 기록 모으기', const Duration(seconds: 48), 17, 48),
        _work('카이', '화면 시안 고치기', const Duration(minutes: 3)),
        _work('미나', '백업 확인하기', const Duration(minutes: 6)),
      ],
      worksTotal: 3,
    ),
  ],
);

/// The home while the PC is off, one answer waiting for it.
final demoOffHome = HostHome(
  pcs: [
    PcView(
      '샘의 PC',
      on: false,
      at: _today(14, 31),
      bots: _bots,
      entries: [demoQuestion, demoSend],
      entriesTotal: 2,
      pending: const {_retry: PendingAnswer('0', waiting: true)},
    ),
  ],
);
