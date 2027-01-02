/// The lists of the owner's PCs, put together from their `view` words
/// (specs/remote-devices §10.4), and asked for while a screen shows them.
/// Nothing here is kept: a phone asks for the whole again as it connects.
library;

import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:garam_remote/garam_remote.dart'
    show EnvelopeClass, Hash, Json, RandomId, SendRequest, SigningKey;
import 'package:garam_remote/garam_remote.dart' as remote;

import '../host_port.dart';
import '../bot_look.dart';
import 'exchange.dart';
import 'outbox.dart';
import 'pages.dart';
import 'peer_state.dart';
import 'sends.dart';
import 'steps.dart';

/// How often a PC is told that its lists are on the screen. It counts for
/// 60 seconds.
const _again = Duration(seconds: 30);

/// The least time between two requests for the whole, and how long one is
/// waited for before another may be made.
const _apart = Duration(seconds: 2);
const _awaited = Duration(seconds: 10);

/// How often a work's steps are asked for while they are on the screen.
const _stepsAgain = Duration(seconds: 2);

/// The states of a work that is no longer in hand.
const _over = {'done', 'failed', 'stopped'};

class HostViews {
  HostViews({
    required this.say,
    required this.write,
    required this.waiting,
    required Future<SigningKey> Function(String recipient, SendButton button)
    approvalKey,
    this.now = DateTime.now,
    this.again = _again,
  }) {
    _sends = Sends(
      say: (host, name, data) => say(host, name, data),
      approvalKey: approvalKey,
    );
  }

  late final Sends _sends;

  /// Sends a word that is worth something now.
  final Future<RandomId> Function(
    Hash host,
    String name,
    Json data, {
    RandomId? id,
  })
  say;

  /// Keeps a word that has to arrive, and gives it to garam.
  final Future<RandomId> Function(Hash host, String name, {Json? data}) write;

  /// What of them the PC has not said it has.
  final Future<List<Waiting>> Function(Hash host) waiting;
  final DateTime Function() now;
  final Duration again;

  final _hosts = <Hash, _Host>{};
  final _changed = StreamController<void>.broadcast(sync: true);
  var _watching = 0;

  /// Set once it is known which PCs there are, none included. Until then
  /// no list is told, so that nothing takes an unread one for an empty one.
  var _known = false;

  /// Set, there is none because the account began another list.
  var _otherList = false;
  Timer? _timer;

  /// The chats that were opened, kept so that one opened again asks only
  /// what changed.
  final _read = <String, _Reading>{};

  /// The works whose steps are on the screen.
  final _steps = <StepsReading>{};
  final _outbox = Outbox();

  /// The PCs of the list by their names. What was held of another is
  /// dropped.
  void pcs(Map<Hash, String> names) {
    _known = true;
    _hosts.removeWhere((id, host) {
      final dropped = !names.containsKey(id);
      if (dropped) host.drop();
      return dropped;
    });
    _read.removeWhere((_, reading) {
      final dropped = !names.containsKey(reading.host);
      if (dropped) reading.drop();
      return dropped;
    });
    _outbox.forgetAllBut(names.keys.toSet());
    _sends.drop((id) => !names.containsKey(id));
    for (final MapEntry(key: id, value: name) in names.entries) {
      final held = _hosts[id];
      if (held != null) {
        held.name = name;
        continue;
      }
      _hosts[id] = _Host(name);
      _ask(id, 'view.get');
    }
    _changed.add(null);
  }

  /// The phone is connected to no PC it could show.
  void none({bool otherList = false}) {
    _otherList = otherList;
    _known = true;
    clear();
  }

  /// Drops everything, and which PCs there are with it.
  void forget() {
    clear();
    _known = false;
  }

  /// A new connection: what changed while there was none is not told, so
  /// every PC is asked for the whole.
  void connected() {
    for (final MapEntry(key: id, value: host) in _hosts.entries) {
      host.forgetNumber();
      // What was lost meanwhile is in the whole that is asked for.
      host.live = null;
      host.stale = false;
      _ask(id, _watching > 0 ? 'view.open' : 'view.get');
      _catchUp(id);
    }
  }

  /// A PC came to garam or left it.
  void presence(Hash id, bool on) {
    final host = _hosts[id];
    if (host == null || host.on == on) return;
    host.on = on;
    if (on) {
      _ask(id, _watching > 0 ? 'view.open' : 'view.get');
      _catchUp(id);
    }
    // What waits shows as held while its PC is off.
    unawaited(_readWaiting(id));
    _changed.add(null);
  }

  /// What was kept of the PC cannot be read, so nothing is said to it or
  /// heard from it until the phone is added again.
  void lost(Hash id) {
    final host = _hosts[id];
    if (host == null || host.lost) return;
    host
      ..answered()
      ..lost = true;
    _changed.add(null);
  }

  /// Takes what a PC said. Every live word of it is to be given, since a
  /// gap in their numbers is how a lost `view` shows.
  void heard(Heard heard) {
    final host = _hosts[heard.from];
    if (host == null) return;
    if (host.lost) {
      host.lost = false;
      _changed.add(null);
    }
    final data = heard.word.name == 'view' ? heard.word.data! : null;
    if (heard.envelopeClass == EnvelopeClass.live) {
      final last = host.live;
      if (last == null || heard.number > last) host.live = heard.number;
      final whole = data?['whole'] == true;
      if (whole && data!['page'] == 1) {
        // The answer holds what was lost before it.
        host.answered();
      } else if (last != null && heard.number > last + 1) {
        // A whole view that lost a page is not the answer any more.
        if (whole) host.answered();
        host.stale = true;
        _settle(heard.from);
        _catchUp(heard.from);
      }
    }
    if (data != null && host.take(data)) _changed.add(null);
    if (heard.word.name == 'chat.page') _page(heard);
    if (heard.word.name case 'send.result' || 'refused') {
      _sends.heard(heard.from, heard.word.answers!, heard.word);
    }
    if (heard.word.name == 'message.part') _part(heard);
    if (heard.word.name == 'steps') _takeSteps(heard);
    if (heard.word.name == 'receipt') {
      _outbox.receipt(heard.from, heard.word.answers!, heard.word.data!);
      // The card as it now stands, ahead of the next view.
      if (heard.word.data!['entry'] case final Json entry) {
        final held = host.entries;
        if (held.containsKey(entry['id'])) held[entry['id']! as String] = entry;
      }
      _changed.add(null);
    }
  }

  /// Asks for the whole where something was lost and the lists are shown.
  void _settle(Hash id) {
    final host = _hosts[id];
    if (host == null || !host.stale || _watching == 0) return;
    if (host.asked != null || host.cooling != null) return;
    host.cooling = Timer(_apart, () {
      host.cooling = null;
      _settle(id);
    });
    host.stale = false;
    _ask(id, 'view.get', whole: true);
  }

  Stream<ChatList> watchChats() => _watch(_chats);

  Stream<Home> watchHome() => _watch(_home);

  /// The chat [chatId] as far as it is held, and again as it changes.
  /// Nothing comes before its PC has answered, unless the PC is off. It
  /// ends once what is held of the chat is dropped.
  Stream<Chat> watchChat(String chatId) => Stream.multi((listener) {
    final reading = _reading(chatId);
    void give() {
      if (reading != null && !identical(_read[chatId], reading)) {
        unawaited(listener.close());
      } else if (_chat(chatId) case final chat?) {
        listener.add(chat);
      }
    }

    give();
    final changes = _changed.stream.listen((_) => give());
    if (reading != null && reading.watching++ == 0) {
      unawaited(_readWaiting(reading.host));
      _get(reading);
      _openChat(reading);
      reading.timer = Timer.periodic(again, (_) {
        // The latest page is asked for until it came.
        if (reading.pages.held == null) _get(reading);
        _openChat(reading);
      });
    }
    listener.onCancel = () {
      changes.cancel();
      if (reading != null && --reading.watching == 0) reading.timer?.cancel();
    };
  });

  /// The steps of the work [work] of a chat that is read, asked for until
  /// it has ended and all of them came. Nothing comes before the PC has
  /// answered.
  Stream<List<WorkStep>> watchSteps(String chatId, String work) =>
      Stream.multi((listener) {
        final chat = _reading(chatId);
        if (chat == null) {
          unawaited(listener.close());
          return;
        }
        final reading = StepsReading(chat.host, chat.chat, work);
        _steps.add(reading);
        final changes = _changed.stream.listen((_) {
          if (_steps.contains(reading) && reading.whole) {
            listener.add(reading.steps);
          }
        });
        _askSteps(reading);
        final timer = Timer.periodic(_stepsAgain, (_) {
          // One that ended and was told whole changes no more.
          if (reading.whole && !chat.pages.inHand(work)) return;
          _askSteps(reading);
        });
        listener.onCancel = () {
          timer.cancel();
          changes.cancel();
          _steps.remove(reading);
        };
      });

  void _askSteps(StepsReading reading) {
    if (!(_hosts[reading.host]?.on ?? false)) return;
    final id = RandomId.random();
    final data = reading.ask(id);
    unawaited(() async {
      try {
        await say(reading.host, 'steps.get', data, id: id);
      } on Object catch (error) {
        debugPrint('steps.get not said: ${error.runtimeType}');
      }
    }());
  }

  void _takeSteps(Heard heard) {
    final data = heard.word.data!;
    for (final reading in _steps.toList()) {
      if (reading.host != heard.from || reading.work != data['work']) continue;
      if (!reading.take(data, answers: heard.word.answers!)) continue;
      if (!reading.whole) _askSteps(reading);
      _changed.add(null);
    }
  }

  _Reading? _reading(String chatId) {
    final chat = _thing(chatId);
    if (chat == null) return null;
    return _read[chatId] ??= _Reading(chat.$1, chat.$2);
  }

  Chat? _chat(String chatId) {
    final reading = _read[chatId];
    if (reading == null) return null;
    final host = _hosts[reading.host];
    final chat = host?.chats[reading.chat];
    if (host == null || chat == null) return null;
    if (reading.pages.held == null && host.on) return null;
    final in_ = chat['bots'] as List<Object?>? ?? const [];
    final bot = in_.isEmpty ? null : host.bots[in_.first! as String];
    return Chat(
      botName: bot?['name'] as String? ?? chat['title']! as String,
      look: _look(bot?['look']),
      state: host._state(bot),
      space: _space(bot?['space']),
      pc: host.name,
      pcOn: host.on && !host.lost,
      pcLost: host.lost,
      older: reading.pages.older,
      entries: [
        ...reading.pages.entries,
        ..._outbox.of(
          reading.host,
          reading.chat,
          pcOn: host.on,
          items: reading.pages.sent,
        ),
      ],
    );
  }

  void _page(Heard heard) {
    final page = heard.word.data!;
    final reading = _read['${heard.from.text}/${page['chat']}'];
    if (reading == null) return;
    final more = reading.pages.take(page, answers: heard.word.answers);
    if (more) _get(reading);
    if (reading.pages.older != More.loading) reading.olderWait?.cancel();
    _changed.add(null);
  }

  void _part(Heard heard) {
    final part = heard.word.data!;
    final reading = _read['${heard.from.text}/${part['chat']}'];
    if (reading == null) return;
    final id = part['message']! as String;
    final more = reading.pages.takePart(part);
    if (reading.pages.restOf(id) != More.loading) {
      reading.restWaits.remove(id)?.cancel();
    }
    if (more) _readOn(reading, id);
    _changed.add(null);
  }

  /// Asks for what is before the chat's entries, unless that is asked.
  Future<void> loadOlder(String chatId) async {
    final reading = _read[chatId];
    if (reading == null || !(_hosts[reading.host]?.on ?? false)) return;
    final before = reading.pages.before;
    if (before == null || reading.pages.older == More.loading) return;
    void failed() {
      reading.olderWait?.cancel();
      if (reading.pages.older != More.loading) return;
      reading.pages.older = More.failed;
      _changed.add(null);
    }

    reading.pages.older = More.loading;
    reading.olderWait = Timer(_awaited, failed);
    _changed.add(null);
    try {
      // Told before it is said: the answer may come before say ends.
      final id = RandomId.random();
      reading.pages.askedForOlder(id);
      await say(reading.host, 'chat.get', {
        'chat': reading.chat,
        'before': before,
      }, id: id);
    } on Object catch (error) {
      debugPrint('chat.get not said: ${error.runtimeType}');
      failed();
    }
  }

  /// Reads the text of a cut entry to its end.
  Future<void> loadRest(String chatId, String entryId) async {
    final reading = _read[chatId];
    if (reading == null || !(_hosts[reading.host]?.on ?? false)) return;
    if (reading.pages.from(entryId) == null) return;
    if (reading.pages.restOf(entryId) == More.loading) return;
    reading.pages.rest(entryId, More.loading);
    _changed.add(null);
    await _readOn(reading, entryId);
  }

  /// Asks for the next part of a cut entry. Each has its own time.
  Future<void> _readOn(_Reading reading, String id) async {
    void failed() {
      reading.restWaits.remove(id)?.cancel();
      if (reading.pages.restOf(id) != More.loading) return;
      reading.pages.rest(id, More.failed);
      _changed.add(null);
    }

    reading.restWaits.remove(id)?.cancel();
    reading.restWaits[id] = Timer(_awaited, failed);
    try {
      await say(reading.host, 'message.get', {
        'chat': reading.chat,
        'message': id,
        'from': reading.pages.from(id),
      });
    } on Object catch (error) {
      debugPrint('message.get not said: ${error.runtimeType}');
      failed();
    }
  }

  /// Asks the chats on the screen for what a lost word may have held.
  void _catchUp(Hash host) {
    for (final reading in _read.values) {
      if (reading.host == host && reading.watching > 0) _get(reading);
    }
  }

  void _get(_Reading reading) => unawaited(() async {
    try {
      // Told before it is said, as for what is older.
      final id = RandomId.random();
      final after = reading.pages.held;
      reading.pages.asked(id);
      await say(reading.host, 'chat.get', {
        'chat': reading.chat,
        'after': ?after,
      }, id: id);
    } on Object catch (error) {
      debugPrint('chat.get not said: ${error.runtimeType}');
    }
  }());

  void _openChat(_Reading reading) => unawaited(() async {
    try {
      await say(reading.host, 'chat.open', {
        'chat': reading.chat,
        'after': ?reading.pages.held,
      });
    } on Object catch (error) {
      debugPrint('chat.open not said: ${error.runtimeType}');
    }
  }());

  /// The time of the word [word] to the PC [host] ran out.
  void ended(Hash host, Waiting word) {
    _outbox.ended(host, word);
    _changed.add(null);
  }

  /// A `send.value` of the PC [from], as the exchange opened it.
  void offered(Hash from, RandomId answers, SendRequest request) =>
      _sends.heard(from, answers, request);

  /// Asks the PC for the whole of what the card would send.
  Future<SendValue> openSend(String cardId) async {
    final (host, id) = _reachable(cardId);
    return _sends.open(host, id, held: cardId, space: _spaceOf);
  }

  /// Approves or refuses what [value] showed.
  Future<void> answerSend(
    SendValue value,
    SendButton button, {
    required bool Function() stands,
  }) async {
    final (host, id) = _reachable(value.cardId);
    final entry = await _sends.answer(
      host,
      value,
      button,
      stands: () => stands() && (_hosts[host]?.on ?? false),
    );
    final held = _hosts[host]?.entries;
    if (entry != null && held != null && held.containsKey(id)) {
      // The card as it now stands, ahead of the next view.
      held[id] = entry;
      _changed.add(null);
    }
  }

  /// The PC and its ID of a card whose PC is on.
  (Hash, String) _reachable(String held) {
    final thing = _thing(held);
    if (thing == null || !_hosts[thing.$1]!.on) {
      throw const HostRefusal(Refusal.unavailable);
    }
    return thing;
  }

  /// Keeps the answer to a card. It fails where the phone could not take
  /// it, and does nothing while an answer to the card has no receipt.
  Future<void> answer(String cardId, String digest, String pick) async {
    final card = _thing(cardId);
    if (card == null) throw StateError('no such card');
    final (host, id) = card;
    if (_outbox.answerTo(host, id) != null) return;
    final word = await write(
      host,
      'card.answer',
      data: {'card': id, 'digest': digest, 'action': 'accept', 'pick': pick},
    );
    _outbox.answered(host, word, card: id, pick: pick);
    await _readWaiting(host);
    _changed.add(null);
  }

  /// Asks the PC not to take the answer to [cardId].
  Future<void> takeBackAnswer(String cardId) async {
    final card = _thing(cardId);
    if (card == null) return;
    final (host, id) = card;
    final sent = _outbox.answerTo(host, id);
    if (sent == null) return;
    final word = await write(host, 'chat.take_back', data: {'sent': sent});
    _outbox.taking(word, sent);
  }

  /// The PC and its ID of what the app holds by [held].
  (Hash, String)? _thing(String held) {
    final cut = held.indexOf('/');
    if (cut < 0) return null;
    final at = held.substring(0, cut);
    final host = _hosts.keys.where((id) => id.text == at).firstOrNull;
    return host == null ? null : (host, held.substring(cut + 1));
  }

  /// Keeps the owner's words for the chat. It fails where the phone could
  /// not take them.
  Future<void> send(String chatId, String text) async {
    final reading = _reading(chatId);
    if (reading == null) throw StateError('no such chat');
    final id = await write(
      reading.host,
      'chat.write',
      data: {
        'chat': reading.chat,
        'text': text,
        'writtenAt': now().millisecondsSinceEpoch,
      },
    );
    _outbox.wrote(reading.host, id, chat: reading.chat, text: text);
    await _readWaiting(reading.host);
    _changed.add(null);
  }

  /// Asks the PC not to do the words [wordsId].
  Future<void> takeBack(String chatId, String wordsId) async {
    final reading = _reading(chatId);
    if (reading == null) return;
    final id = await write(
      reading.host,
      'chat.take_back',
      data: {'sent': wordsId},
    );
    _outbox.taking(id, wordsId);
  }

  /// Writes words that were not delivered once more.
  Future<void> sendAgain(String chatId, String wordsId) async {
    final reading = _reading(chatId);
    if (reading == null) return;
    final text = _outbox.text(reading.host, reading.chat, wordsId);
    if (text == null) return;
    await send(chatId, text);
    _outbox.forget(wordsId);
    _changed.add(null);
  }

  Future<void> _readWaiting(Hash host) async {
    try {
      if (_outbox.waiting(host, await waiting(host))) _changed.add(null);
    } on Object catch (error) {
      debugPrint('what waits was not read: ${error.runtimeType}');
    }
  }

  /// Drops everything, as the phone is forgotten.
  void clear() {
    _sends.drop((_) => true);
    for (final host in _hosts.values) {
      host.drop();
    }
    _hosts.clear();
    for (final reading in _read.values) {
      reading.drop();
    }
    _read.clear();
    _outbox.clear();
    _changed.add(null);
  }

  Stream<T> _watch<T>(T Function() read) => Stream.multi((listener) {
    void give() {
      if (_known) listener.add(read());
    }

    give();
    final changes = _changed.stream.listen((_) => give());
    if (_watching++ == 0) {
      _open();
      _timer = Timer.periodic(again, (_) => _open());
    }
    listener.onCancel = () {
      changes.cancel();
      if (--_watching == 0) _timer?.cancel();
    };
  });

  void _open() {
    for (final id in _hosts.keys.toList()) {
      _settle(id);
      _ask(id, 'view.open');
    }
  }

  void _ask(Hash id, String name, {bool whole = false}) {
    final host = _hosts[id]!;
    final number = whole ? null : host.number;
    if (number == null) {
      host.asked?.cancel();
      host.asked = Timer(_awaited, () {
        host.asked = null;
        _settle(id);
      });
    }
    unawaited(() async {
      try {
        await say(id, name, {'after': ?number});
      } on Object catch (error) {
        // It is said again, or the PC is asked as it comes.
        debugPrint('$name not said: ${error.runtimeType}');
        if (number == null) host.answered();
      }
    }());
  }

  ChatList _chats() {
    if (_hosts.isEmpty) return const NoHost();
    final rows = [
      for (final MapEntry(key: id, value: host) in _hosts.entries)
        ...host.rows(id),
    ]..sort((a, b) => b.at!.compareTo(a.at!));
    return HostChats(rows);
  }

  Home _home() {
    if (_hosts.isEmpty) {
      return _otherList ? const OtherListHome() : const NoHomeHost();
    }
    return HostHome(
      pcs: [
        for (final MapEntry(key: id, value: host) in _hosts.entries)
          if (host.at case final at? when !host.lost)
            host.view(id, at, _outbox.pending(id, pcOn: host.on)),
      ],
      missing: [
        for (final host in _hosts.values)
          if (host.at == null && !host.lost) host.name,
      ],
      lost: [
        for (final host in _hosts.values)
          if (host.lost) host.name,
      ],
    );
  }
}

/// One chat that was opened.
class _Reading {
  _Reading(this.host, this.chat);

  final Hash host;

  /// Its ID at the PC.
  final String chat;
  final pages = ChatPages();
  var watching = 0;
  Timer? timer;

  /// Run while an older page or a part is awaited.
  Timer? olderWait;
  final restWaits = <String, Timer>{};

  void drop() {
    timer?.cancel();
    olderWait?.cancel();
    for (final wait in restWaits.values) {
      wait.cancel();
    }
  }
}

/// What is held of one PC, as its words had it.
class _Host {
  _Host(this.name);

  String name;
  var on = false;
  var lost = false;

  /// The last view all pages of which came.
  int? number;
  DateTime? at;

  final bots = <String, Json>{};
  final chats = <String, Json>{};
  final entries = <String, Json>{};
  final works = <String, Json>{};
  int? entriesTotal;
  int? worksTotal;

  /// The view being put together.
  int? _number;
  var _whole = false;
  final _pages = <int>{};
  final _given = <Map<String, Json>, Set<String>>{};
  final _gone = <Json>[];

  /// The highest live number that came of it.
  int? live;

  /// Set where a view may have been lost and the whole not asked for since.
  var stale = false;

  /// Runs while the whole is awaited.
  Timer? asked;

  /// Runs while the whole may not be asked for again.
  Timer? cooling;

  void answered() {
    asked?.cancel();
    asked = null;
  }

  void drop() {
    answered();
    cooling?.cancel();
    cooling = null;
  }

  void forgetNumber() {
    number = null;
    _number = null;
  }

  /// Takes one page. Answers false for one of a view older than what is
  /// held.
  bool take(Json data) {
    final theirs = data['number']! as int;
    final made = DateTime.fromMillisecondsSinceEpoch(data['at']! as int);
    if (number case final held? when theirs < held) {
      if (!made.isAfter(at!)) return false;
    }
    final whole = data['whole']! as bool;
    if (theirs != _number || whole != _whole) {
      _number = theirs;
      _whole = whole;
      _pages.clear();
      _given.clear();
      _gone.clear();
    }
    for (final (member, held) in [
      ('bots', bots),
      ('chats', chats),
      ('entries', entries),
      ('works', works),
    ]) {
      final given = _given.putIfAbsent(held, () => {});
      for (final one in _list(data[member])) {
        final id = one['id']! as String;
        held[id] = one;
        given.add(id);
      }
    }
    entriesTotal = data['entriesTotal'] as int? ?? entriesTotal;
    worksTotal = data['worksTotal'] as int? ?? worksTotal;
    _gone.addAll(_list(data['gone']));
    _pages.add(data['page']! as int);

    // A view with a page missing deletes nothing.
    if (_pages.length < (data['pages']! as int)) return true;
    if (whole) {
      for (final MapEntry(key: held, value: given) in _given.entries) {
        held.removeWhere((id, _) => !given.contains(id));
      }
    }
    for (final {'kind': kind as String, 'id': id as String} in _gone) {
      switch (kind) {
        case 'bot':
          bots.remove(id);
        case 'chat':
          chats.remove(id);
        case 'work':
          works.remove(id);
        case 'card' || 'task' || 'meeting':
          entries.remove(id);
      }
    }
    number = theirs;
    at = made;
    return true;
  }

  static Iterable<Json> _list(Object? member) =>
      (member as List<Object?>? ?? const []).cast<Json>();

  Iterable<ChatSummary> rows(Hash id) sync* {
    final questions = <String, Json>{};
    for (final entry in entries.values) {
      if (entry case {
        'state': 'open',
        'kind': 'choose' || 'contact' || 'send',
        'chat': final String chat,
      }) {
        final held = questions[chat];
        if (held == null || (held['at']! as int) < (entry['at']! as int)) {
          questions[chat] = entry;
        }
      }
    }
    final of = <Object?, int>{};
    for (final chat in chats.values) {
      if (chat['archived'] == true) continue;
      final bots = chat['bots'] as List<Object?>? ?? const [];
      if (bots.isNotEmpty) of[bots.first] = (of[bots.first] ?? 0) + 1;
    }
    for (final chat in chats.values) {
      if (chat['archived'] == true) continue;
      final chatId = chat['id']! as String;
      final question = questions[chatId];
      final last = chat['last'] as Json?;
      // A chat in which nothing was said has no row.
      if (question == null && last == null) continue;
      final in_ = chat['bots'] as List<Object?>? ?? const [];
      final bot = in_.isEmpty ? null : bots[in_.first! as String];
      final name = bot?['name'] as String? ?? chat['title']! as String;
      final several = in_.isNotEmpty && of[in_.first]! > 1;
      yield ChatSummary(
        id: _held(id, chatId),
        botName: name,
        chatName: several && chat['title'] != name
            ? chat['title']! as String
            : null,
        look: _look(bot?['look']),
        state: _state(bot),
        space: _space(bot?['space']),
        latest: question != null
            ? OpenQuestion(
                question['title'] as String? ?? question['text']! as String,
              )
            : LatestMessage(last!['text']! as String),
        at: _time(
          [
            question?['at'] as int? ?? 0,
            last?['at'] as int? ?? 0,
          ].reduce((a, b) => a > b ? a : b),
        ),
      );
    }
  }

  PcView view(Hash id, DateTime made, Map<String, PendingAnswer> pending) {
    final open = [
      for (final entry in entries.values)
        if (entry['state'] != 'withdrawn') _entry(id, entry),
    ]..sort((a, b) => b.at.compareTo(a.at));
    final inHand = [
      for (final work in works.values)
        if (!_over.contains(work['state'])) work,
    ]..sort((a, b) => _started(b).compareTo(_started(a)));
    return PcView(
      name,
      on: on,
      at: made,
      pending: {
        for (final MapEntry(key: card, value: answer) in pending.entries)
          _held(id, card): answer,
      },
      bots: {
        for (final bot in bots.values)
          bot['id']! as String: Bot(
            bot['name']! as String,
            _look(bot['look']),
            _space(bot['space']),
            state: _state(bot),
          ),
      },
      entries: open,
      entriesTotal: entriesTotal ?? open.length,
      works: [for (final work in inHand) _work(id, work)],
      worksTotal: worksTotal ?? inHand.length,
    );
  }

  static int _started(Json work) => work['startedAt'] as int? ?? 0;

  Entry _entry(Hash host, Json entry) {
    final buttons = [
      for (final button in _list(entry['buttons']))
        CardButton(
          button['const']! as String,
          title: button['title'] as String?,
          note: button['note'] as String?,
        ),
    ];
    final answer = entry['answer'] as Json?;
    final chat = entry['chat'] as String?;
    return Entry(
      _held(host, entry['id']! as String),
      kind:
          EntryKind.values.asNameMap()[entry['kind']! as String] ??
          EntryKind.other,
      botId: entry['bot']! as String,
      chatId: chat == null ? null : _held(host, chat),
      title: entry['title'] as String?,
      text: entry['text']! as String,
      buttons: buttons,
      facts: [
        for (final fact in _list(entry['facts']))
          Fact(
            fact['name']! as String,
            fact['value']! as String,
            of: fact['of'] as String?,
          ),
      ],
      digest: entry['digest'] as String?,
      at: _time(entry['at']! as int),
      here: entry['here']! as bool,
      answered: entry['state'] != 'answered'
          ? null
          : Answered(
              answer?['words'] as String? ??
                  buttons
                      .where((button) => button.pick == answer?['pick'])
                      .firstOrNull
                      ?.label ??
                  '',
              device: answer?['device'] as String?,
            ),
    );
  }

  Work _work(Hash host, Json work) {
    final chat = work['chat'] as String?;
    final started = work['startedAt'] as int?;
    return Work(
      _held(host, work['id']! as String),
      botId: work['bot']! as String,
      chatId: chat == null ? null : _held(host, chat),
      name: work['name'] as String?,
      done: work['done'] as int?,
      total: work['total'] as int?,
      startedAt: started == null ? null : _time(started),
    );
  }

  BotState _state(Json? bot) => !on
      ? BotState.off
      : switch (bot?['state']) {
          'offline' => BotState.off,
          'working' => BotState.working,
          _ => BotState.idle,
        };
}

/// The ID the app holds a thing of the PC [host] by: two PCs may draw the
/// same one.
String _held(Hash host, String id) => '${host.text}/$id';

DateTime _time(int milliseconds) =>
    DateTime.fromMillisecondsSinceEpoch(milliseconds);

Space _space(Object? member) => _spaceOf(remote.Space.of(member));

Space _spaceOf(remote.Space space) => switch (space) {
  remote.PersonalSpace() => const Personal(),
  remote.OrganizationSpace(:final name) => Organization(name),
  remote.UnknownSpace() => const SpaceNotKnown(),
};

/// The look as the host's app wrote it, a part that is not understood left
/// out.
BotLook _look(Object? member) {
  Object? parts;
  if (member is String) {
    try {
      parts = jsonDecode(member);
    } on FormatException {
      parts = null;
    }
  }
  final look = parts is Map ? parts : const <Object?, Object?>{};
  return BotLook(
    BotColor.values.asNameMap()[look['color']] ?? BotColor.indigo,
    face: BotFace.values.asNameMap()[look['face']],
    head: BotHeadwear.values.asNameMap()[look['head']],
    tool: BotTool.values.asNameMap()[look['tool']],
  );
}
