import 'dart:async';

import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/unlinked_host.dart';
import 'package:garam_mobile/host/host_port.dart';

/// A port whose one chat is whatever the test last showed it, and which
/// records what the app asks of it.
class ScriptedHost extends UnlinkedHost {
  ScriptedHost(
    this.entries, {
    this.pcOn = true,
    this.pcLost = false,
    this.home = const HostHome(),
    this.older = More.none,
  });

  More older;

  List<ChatEntry> entries;
  bool pcOn;
  bool pcLost;
  final asked = <String>[];

  /// Where set, words are not taken.
  Object? refusal;

  final _chat = StreamController<Chat>.broadcast();

  Chat get _now => Chat(
    botName: '진',
    look: const BotLook(BotColor.indigo),
    state: BotState.idle,
    space: const Organization('가람'),
    pc: '샘의 PC',
    pcOn: pcOn,
    pcLost: pcLost,
    entries: entries,
    older: older,
  );

  void show(List<ChatEntry> next) {
    entries = next;
    _chat.add(_now);
  }

  HostHome home;
  final _homes = StreamController<Home>.broadcast();

  void showHome(HostHome next) {
    home = next;
    _homes.add(next);
  }

  @override
  Stream<Home> watchHome() async* {
    yield home;
    yield* _homes.stream;
  }

  @override
  Future<void> answer(String cardId, String digest, String pick) async {
    if (refusal case final refusal?) throw refusal;
    asked.add('answer $cardId $digest $pick');
  }

  @override
  Future<void> takeBackAnswer(String cardId) async =>
      asked.add('takeBackAnswer $cardId');

  /// What the PC gives for a send, or what it throws instead.
  Object sendValue = const HostRefusal(Refusal.unavailable);

  @override
  Future<void> loadOlder(String chatId) async => asked.add('loadOlder');

  @override
  Future<void> loadRest(String chatId, String entryId) async =>
      asked.add('loadRest $entryId');

  @override
  Future<SendValue> openSend(String cardId) async {
    asked.add('openSend $cardId');
    return switch (sendValue) {
      final SendValue value => value,
      final Future<SendValue> later => later,
      final thrown => throw thrown,
    };
  }

  /// Set, an answer to a send waits for it.
  Future<void>? answering;

  /// Whether what was last answered is still to be given.
  bool Function()? stands;

  @override
  Future<void> answerSend(
    SendValue value,
    SendButton button, {
    required bool Function() stands,
  }) async {
    asked.add('answerSend ${value.value} ${button.name}');
    this.stands = stands;
    await answering;
    if (refusal case final refusal?) throw refusal;
  }

  @override
  Stream<Chat> watchChat(String chatId) async* {
    yield _now;
    yield* _chat.stream;
  }

  @override
  Future<void> send(String chatId, String text) async {
    if (refusal case final refusal?) throw refusal;
    asked.add('send $text');
  }

  @override
  Future<void> takeBack(String chatId, String wordsId) async =>
      asked.add('takeBack $wordsId');

  @override
  Future<void> sendAgain(String chatId, String wordsId) async =>
      asked.add('sendAgain $wordsId');
}
