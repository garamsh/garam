/// A company server's bot for the demo build and the widget tests.
library;

import 'dart:async';

import 'package:garam_mobile/chat/org_chats_port.dart';
import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/host_port.dart';

import 'fake_host.dart';

const _id = 'org:grn:daehan/iam/bot/release';
const _name = '배포 봇';
const _org = Organization('대한상사');
const _look = BotLook(BotColor.teal);

class FakeOrgChats implements OrgChatsPort {
  final _entries = <ChatEntry>[
    const OwnerWords('o1', '어제 배포한 판에 남은 문제 있어?'),
    BotReply(
      'o2',
      '남은 문제는 없습니다. 오류 비율은 배포 전과 같고, 대기 중인 배포도 없습니다.',
      at: demoNow.subtract(const Duration(hours: 1)),
    ),
  ];
  final _changed = StreamController<void>.broadcast();

  Stream<T> _watch<T>(T Function() read) => Stream.multi((out) {
    out.add(read());
    final heard = _changed.stream.listen((_) => out.add(read()));
    out.onCancel = heard.cancel;
  });

  @override
  Stream<OrgChatList> watchChats() => _watch(
    () => OrgChatList([
      ChatSummary(
        id: _id,
        botName: _name,
        look: _look,
        state: BotState.idle,
        space: _org,
        latest: LatestMessage(switch (_entries.last) {
          BotReply(:final text) || OwnerWords(:final text) => text,
          _ => '',
        }),
        at: demoNow.subtract(const Duration(hours: 1)),
      ),
    ]),
  );

  @override
  Future<void> refresh() async {}

  @override
  Stream<Chat> watchChat(String chatId) => _watch(
    () => Chat(
      botName: _name,
      look: _look,
      state: BotState.idle,
      space: _org,
      pc: '',
      pcOn: true,
      entries: [..._entries],
    ),
  );

  @override
  Future<void> send(String chatId, String text) async {
    _entries.add(OwnerWords('o${_entries.length + 1}', text));
    _changed.add(null);
  }

  @override
  Future<void> stop(String chatId, String workId) async {}

  @override
  Future<void> sendAgain(String chatId, String wordsId) async {}

  @override
  Future<void> takeBack(String chatId, String wordsId) async {}

  @override
  Future<void> loadOlder(String chatId) async {}

  @override
  Future<void> loadRest(String chatId, String entryId) async {}

  @override
  Stream<List<WorkStep>> watchSteps(String chatId, String workId) =>
      const Stream.empty();
}
