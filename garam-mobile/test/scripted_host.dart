import 'dart:async';

import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/host/unlinked_host.dart';
import 'package:garam_mobile/host/host_port.dart';

/// A port whose one chat is whatever the test last showed it, and which
/// records what the app asks of it.
class ScriptedHost extends UnlinkedHost {
  ScriptedHost(this.entries, {this.pcOn = true});

  List<ChatEntry> entries;
  bool pcOn;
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
    entries: entries,
  );

  void show(List<ChatEntry> next) {
    entries = next;
    _chat.add(_now);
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
