/// The chats with organizations' bots over garam's
/// `/orgs/{org}/chat/*`. What is read is held in memory while it is
/// watched, and the words still on their way while their session lasts.
library;

import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';

import '../api/garam_api.dart';
import '../api/new_id.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart';
import 'org_chats_port.dart';

const _prefix = 'org:';

/// A bot of an organization as the chat list last read it.
class _Bot {
  _Bot(this.name, this.look, this.orgName, {this.working = false, this.note});

  final String name, orgName;
  final BotLook look;
  bool working;

  /// What stands in the way of it, null where nothing is known to.
  ChatNote? note;
}

class _Words {
  _Words(this.text);

  final String text;

  /// One name for all sends of these words, so that garam keeps them
  /// once.
  final request = newId();
  var failed = false;

  /// Why garam will not take them however often they are sent.
  WordsRefusal? refusal;
}

class _Listing {
  _Listing(this.out);

  final StreamController<OrgChatList> out;
  final rows = <String, List<ChatSummary>>{};
  Timer? timer;
  var asked = 0;
}

class _Open {
  _Open(this.id, this.out);

  final String id;
  final StreamController<Chat> out;

  /// garam's messages, the oldest first.
  var held = <Map<String, Object?>>[];
  var read = false;
  String? older;
  var olderState = More.none;
  var canPost = true;

  /// garam's works of the chat, by the message each is for, the latest
  /// first.
  var works = <String, Map<String, Object?>>{};
  var stopFailed = false;

  /// The chat's latest cards, the oldest first.
  var cards = <Map<String, Object?>>[];

  /// How the last read failed.
  ChatNote? note;
  String? marked;
  Timer? timer;
  var turn = 0;
  var ticks = 0;
}

class GaramOrgChats implements OrgChatsPort {
  GaramOrgChats(
    this._call, {
    required this.orgs,
    required this.session,
    this.front = _always,
    this.chatEvery = const Duration(seconds: 2),
    this.listEvery = const Duration(seconds: 30),
  });

  final ApiCall _call;

  /// The names of the person's organizations by slug.
  final Future<Map<String, String>> Function() orgs;

  /// Changes whenever a sign-in begins or ends.
  final int Function() session;

  /// Whether the app is the one in use: nothing is read or marked
  /// behind.
  final bool Function() front;
  final Duration chatEvery, listEvery;

  static bool _always() => true;

  final _bots = <String, _Bot>{};
  final _out = <String, List<_Words>>{};

  /// The last post of each chat, which the next one follows, so that
  /// garam keeps words in the order they were sent.
  final _posting = <String, Future<void>>{};
  final _lists = <_Listing>{};
  final _open = <_Open>{};
  int? _held;

  /// Drops what was read for another session, and says whose it is now.
  int _mine() {
    final now = session();
    if (now != _held) {
      _held = now;
      _bots.clear();
      _out.clear();
      _posting.clear();
      for (final list in _lists) {
        list.rows.clear();
      }
      for (final chat in _open) {
        _forget(chat);
      }
    }
    return now;
  }

  void _forget(_Open chat) {
    chat
      ..turn += 1
      ..held = []
      ..read = false
      ..older = null
      ..olderState = More.none
      ..works = {}
      ..cards = []
      ..stopFailed = false
      ..marked = null;
  }

  static String _org(String id) =>
      id.substring(_prefix.length + 'grn:'.length, id.indexOf('/'));

  static String _grn(String id) => id.substring(_prefix.length);

  static bool _isBot(Object? grn, String org) =>
      grn is String && grn.startsWith('grn:$org/iam/bot/');

  // The list.

  @override
  Stream<OrgChatList> watchChats() {
    late final _Listing list;
    final out = StreamController<OrgChatList>.broadcast(
      onListen: () {
        _lists.add(list);
        unawaited(_readList(list));
        list.timer = Timer.periodic(listEvery, (_) {
          if (front()) unawaited(_readList(list));
        });
      },
      onCancel: () {
        _lists.remove(list);
        list.timer?.cancel();
        list.rows.clear();
      },
    );
    list = _Listing(out);
    return out.stream;
  }

  @override
  Future<void> refresh() =>
      Future.wait([for (final list in _lists) _readList(list)]);

  Future<void> _readList(_Listing list) async {
    final session = _mine();
    final asked = ++list.asked;
    bool stale() =>
        asked != list.asked || session != this.session() || list.out.isClosed;
    final Map<String, String> mine;
    try {
      mine = await orgs();
    } on Exception catch (error) {
      debugPrint('organizations unread: ${error.runtimeType}');
      if (!stale()) list.out.add(_listed(list, const [], unreached: true));
      return;
    }
    final unread = <String>[];
    // Each organization is asked by itself, and one that cannot be read
    // keeps nothing of the others back.
    final read = await Future.wait([
      for (final MapEntry(key: org, value: name) in mine.entries)
        _rows(org, name).then<(String, List<ChatSummary>?)>(
          (rows) => (org, rows),
          onError: (Object error) {
            debugPrint('bots unread: ${error.runtimeType}');
            unread.add(name);
            return (org, null);
          },
        ),
    ]);
    if (stale()) return;
    list.rows.removeWhere((org, _) => !mine.containsKey(org));
    for (final (org, rows) in read) {
      if (rows != null) list.rows[org] = rows;
    }
    list.out.add(_listed(list, unread));
  }

  OrgChatList _listed(
    _Listing list,
    List<String> unread, {
    bool unreached = false,
  }) {
    final rows = [for (final of in list.rows.values) ...of]
      ..sort(
        (a, b) => switch ((a.at, b.at)) {
          (final a?, final b?) => b.compareTo(a),
          (null, null) => a.botName.compareTo(b.botName),
          (null, _) => 1,
          (_, null) => -1,
        },
      );
    return OrgChatList(rows, unread: unread, unreached: unreached);
  }

  /// One organization's rows; none where the person may not chat there.
  Future<List<ChatSummary>> _rows(String org, String orgName) async {
    final session = this.session();
    final List<Map<String, Object?>> bots;
    final chats = <String, Map<String, Object?>>{};
    try {
      final listed = await ask(
        _call,
        'GET',
        apiPath(['orgs', org, 'chat', 'bots']),
      );
      bots = objects(listed['bots']).toList();
      String? token;
      do {
        final body = await ask(
          _call,
          'GET',
          apiPath(['me', 'chats'], {'org': org, 'pageToken': ?token}),
        );
        for (final read in objects(body['orgs'])) {
          if (read['state'] case 'unavailable' || 'slow') {
            throw const ApiUnanswered();
          }
        }
        for (final chat in objects(body['conversations'])) {
          if (chat['org'] == org &&
              chat['group'] != true &&
              _isBot(chat['with'], org)) {
            chats[chat['with']! as String] = chat;
          }
        }
        token = text(body['nextPageToken']);
      } while (token != null);
    } on ApiRefused catch (refused) {
      if (refused.status == 403 || refused.status == 404) return const [];
      rethrow;
    }
    if (session != this.session()) return const [];
    final rows = <ChatSummary>[];
    for (final bot in bots) {
      final grn = bot['grn'];
      if (!_isBot(grn, org)) continue;
      final chat = chats.remove(grn);
      if (chat?['archived'] == true) continue;
      final known = _known(bot, orgName, chat);
      rows.add(_row('$_prefix$grn', known, chat));
    }
    // What is left is a chat whose bot the person is offered no more.
    for (final MapEntry(key: grn, value: chat) in chats.entries) {
      if (chat['archived'] == true) continue;
      final name = text(chat['withName']) ?? text(chat['name']);
      if (name == null) continue;
      final known = _Bot(
        name,
        const BotLook(BotColor.indigo),
        orgName,
        note: chat['gone'] == true ? ChatNote.gone : ChatNote.notAllowed,
      );
      rows.add(_row('$_prefix$grn', known, chat));
    }
    return rows;
  }

  _Bot _known(
    Map<String, Object?> bot,
    String orgName,
    Map<String, Object?>? chat,
  ) => _Bot(
    text(bot['name']) ?? '',
    lookOf(bot['look']) ?? const BotLook(BotColor.indigo),
    orgName,
    working: objects(
      chat?['works'],
    ).any((work) => work['state'] == 'running' || work['state'] == 'waiting'),
    note: _away(bot['availability']),
  );

  /// Why a bot cannot take a turn, as the desktop reads garam's
  /// judgement (ADR-0197); null where it can, or where garam did not
  /// judge.
  static ChatNote? _away(Object? availability) {
    if (availability is! Map) return null;
    final reason = availability['reason'];
    return switch (availability['status']) {
      'True' => null,
      'False' => switch (reason) {
        'BotInvalid' => ChatNote.botSetupFailed,
        'Stopped' ||
        'Paused' ||
        'DiskFull' ||
        'NotFromGaram' => ChatNote.botStopped,
        'Queued' ||
        'Starting' ||
        'WaitingForWorkspace' ||
        'WaitingForGateway' ||
        'NotReady' => ChatNote.botStarting,
        _ => ChatNote.botNotResponding,
      },
      _ => switch (reason) {
        'PlaceUnreachable' => ChatNote.placeOffline,
        'NotReported' => ChatNote.noReport,
        _ => ChatNote.botNotResponding,
      },
    };
  }

  ChatSummary _row(String id, _Bot bot, Map<String, Object?>? chat) {
    _bots[id] = bot;
    final last = chat?['last'];
    final said = last is Map ? text(last['body']) ?? '' : '';
    final failure = last is Map ? _failure(last['failure']) : null;
    return ChatSummary(
      id: id,
      botName: bot.name,
      chatName: text(chat?['name']),
      look: bot.look,
      state: bot.note != null
          ? BotState.off
          : bot.working
          ? BotState.working
          : BotState.idle,
      space: Organization(bot.orgName),
      latest: failure == null
          ? LatestMessage(said)
          : LatestFailure(said, failure),
      at: last is Map ? time(last['sentAt']) : null,
    );
  }

  /// The reason of a task that failed with nothing said before.
  static String? _failure(Object? failure) =>
      failure is Map && failure['alone'] == true
      ? text(failure['reason'])
      : null;

  // One chat.

  @override
  Stream<Chat> watchChat(String chatId) {
    late final _Open chat;
    final out = StreamController<Chat>.broadcast(
      onListen: () {
        _mine();
        _open.add(chat);
        _show(chat);
        unawaited(_tick(chat));
      },
      onCancel: () {
        _open.remove(chat);
        chat.timer?.cancel();
        _forget(chat);
      },
    );
    chat = _Open(chatId, out);
    return out.stream;
  }

  /// Reads the chat, and again [chatEvery] after that.
  Future<void> _tick(_Open chat) async {
    chat.timer?.cancel();
    final turn = ++chat.turn;
    final session = _mine();
    if (front()) {
      // The bot's own state moves more slowly than what is said.
      final every = listEvery.inMicroseconds ~/ chatEvery.inMicroseconds;
      final bot = chat.ticks++ % every == 0 ? _readBot(chat) : null;
      await _readLatest(chat, session);
      await _readWorks(chat, session);
      await _readCards(chat, session);
      if (bot != null) {
        await bot;
        if (turn == chat.turn) _show(chat);
      }
    }
    if (turn != chat.turn && session == this.session()) return;
    if (!_open.contains(chat)) return;
    chat.timer = Timer(chatEvery, () => unawaited(_tick(chat)));
  }

  Future<void> _readBot(_Open chat) async {
    final session = this.session();
    final org = _org(chat.id);
    final known = _bots[chat.id];
    if (known == null) return;
    try {
      final listed = await ask(
        _call,
        'GET',
        apiPath(['orgs', org, 'chat', 'bots']),
      );
      if (session != this.session()) return;
      final bot = objects(listed['bots'])
          .where((bot) => bot['grn'] == _grn(chat.id))
          .firstOrNull;
      if (bot == null) {
        if (known.note != ChatNote.gone) known.note = ChatNote.notAllowed;
      } else {
        known.note = _away(bot['availability']);
      }
    } on Exception catch (error) {
      // What the chat's own read says of it stands.
      debugPrint('bot unread: ${error.runtimeType}');
    }
  }

  Future<void> _readLatest(_Open chat, int session) async {
    final turn = chat.turn;
    bool stale() => turn != chat.turn || session != this.session();
    final Map<String, Object?> body;
    try {
      body = await ask(
        _call,
        'GET',
        apiPath(
          ['orgs', _org(chat.id), 'chat', 'messages'],
          {'with': _grn(chat.id)},
        ),
      );
    } on ApiRefused catch (refused) {
      if (stale()) return;
      chat.note = switch (refused.status) {
        401 || 403 => ChatNote.refused,
        404 => ChatNote.gone,
        _ => ChatNote.unreached,
      };
      // Nothing stays of a chat the person may no longer read.
      if (chat.note!.closes) {
        chat
          ..held = []
          ..older = null
          ..olderState = More.none
          ..works = {}
          ..cards = [];
        _out.remove(chat.id);
      }
      _show(chat);
      return;
    } on ApiUnanswered {
      if (stale()) return;
      chat.note = ChatNote.unreached;
      _show(chat);
      return;
    }
    if (stale()) return;
    chat
      ..note = null
      ..canPost = body['canPost'] != false;
    _take(
      chat,
      objects(body['messages']).toList(),
      text(body['nextPageToken']),
    );
    _show(chat);
    await _mark(chat);
  }

  static bool _inHand(Map<String, Object?> work) =>
      work['state'] == 'running' || work['state'] == 'waiting';

  /// The latest works of the chat; the older ones draw no line here.
  Future<void> _readWorks(_Open chat, int session) async {
    final turn = chat.turn;
    if (chat.note?.closes ?? false) return;
    var works = <String, Map<String, Object?>>{};
    try {
      final body = await ask(
        _call,
        'GET',
        apiPath(
          ['orgs', _org(chat.id), 'chat', 'works'],
          {'with': _grn(chat.id)},
        ),
      );
      works = {
        for (final work in objects(body['works'])) ?text(work['message']): work,
      };
    } on ApiRefused catch (refused) {
      // A chat with no message yet, or a garam with no works.
      if (refused.status != 404) return;
    } on ApiUnanswered {
      return;
    }
    if (turn != chat.turn || session != this.session()) return;
    chat.works = works;
    _bots[chat.id]?.working = works.values.any(_inHand);
    if (!works.values.any(_inHand)) chat.stopFailed = false;
    _show(chat);
  }

  /// The latest cards of the chat; each is drawn under the message
  /// whose turn asked it.
  Future<void> _readCards(_Open chat, int session) async {
    final turn = chat.turn;
    if (chat.note?.closes ?? false) return;
    var cards = <Map<String, Object?>>[];
    try {
      final body = await ask(
        _call,
        'GET',
        apiPath(
          ['orgs', _org(chat.id), 'chat', 'cards'],
          {'with': _grn(chat.id)},
        ),
      );
      cards = objects(body['cards']).toList().reversed.toList();
    } on ApiRefused catch (refused) {
      // A chat with no message yet, or a garam with no cards.
      if (refused.status != 404) return;
    } on ApiUnanswered {
      return;
    }
    if (turn != chat.turn || session != this.session()) return;
    chat.cards = cards;
    _show(chat);
  }

  static CardLine? _card(Map<String, Object?> card, String bot) {
    final id = text(card['id']);
    if (id == null) return null;
    return CardLine(
      'card:$id',
      org: bot.substring('grn:'.length, bot.indexOf('/')),
      bot: bot,
      card: id,
      text: text(card['message']) ?? '',
      waits: card['state'] == 'open',
    );
  }

  @override
  Future<void> stop(String chatId, String workId) async {
    final session = _mine();
    for (final chat in _open.where((chat) => chat.id == chatId).toList()) {
      var failed = false;
      try {
        await ask(
          _call,
          'POST',
          apiPath(['orgs', _org(chatId), 'chat', 'works', workId, 'stop']),
        );
      } on Exception catch (error) {
        debugPrint('work not stopped: ${error.runtimeType}');
        failed = true;
      }
      if (session != this.session()) return;
      chat.stopFailed = failed;
      _show(chat);
      unawaited(_tick(chat));
    }
  }

  /// Puts the latest page over what is held.
  void _take(_Open chat, List<Map<String, Object?>> page, String? older) {
    final from = page.isEmpty
        ? -1
        : chat.held.indexWhere((held) => held['id'] == page.first['id']);
    if (older != null && from >= 0) {
      chat.held = [...chat.held.take(from), ...page];
    } else {
      // The whole chat, its first read, or so much new that the page no
      // longer meets what is held.
      chat
        ..held = page
        ..older = older
        ..olderState = older == null ? More.none : More.there;
    }
    chat.read = true;
    final kept = {for (final message in page) message['requestId']};
    _out[chat.id]?.removeWhere((words) => kept.contains(words.request));
  }

  Future<void> _mark(_Open chat) async {
    final last = chat.held.lastOrNull;
    final id = text(last?['id']);
    if (id == null || id == chat.marked || last!['sender'] != _grn(chat.id)) {
      return;
    }
    try {
      await ask(
        _call,
        'POST',
        apiPath(
          ['orgs', _org(chat.id), 'chat', 'read'],
          {'with': _grn(chat.id), 'upTo': id},
        ),
      );
      chat.marked = id;
    } on Exception catch (error) {
      // Asked again after the next read.
      debugPrint('read not marked: ${error.runtimeType}');
    }
  }

  void _show(_Open chat) {
    final bot = _bots[chat.id];
    if (bot == null || chat.out.isClosed) return;
    final grn = _grn(chat.id);
    final note = switch (chat.note) {
      final note? when note.closes => note,
      _ when !chat.canPost => ChatNote.gone,
      final note => note ?? (chat.stopFailed ? ChatNote.stopFailed : bot.note),
    };
    final waiting = _out[chat.id] ?? const <_Words>[];
    // Nothing is shown before garam answered or the phone holds words.
    if (!chat.read && chat.note == null && waiting.isEmpty) return;
    chat.out.add(
      Chat(
        botName: bot.name,
        look: bot.look,
        state: bot.working ? BotState.working : BotState.idle,
        space: Organization(bot.orgName),
        pc: '',
        pcOn: true,
        older: chat.olderState,
        note: note,
        entries: [
          for (final message in chat.held) ...[
            ?_entry(message, grn),
            ?_work(chat.works[message['id']]),
            for (final card in chat.cards)
              if (card['turn'] == message['id']) ?_card(card, grn),
          ],
          if (!(note?.closes ?? false))
            for (final words in waiting)
              OwnerWords(
                words.request,
                words.text,
                delivery: words.refusal != null
                    ? Delivery.refused
                    : words.failed
                    ? Delivery.notDelivered
                    : Delivery.posting,
                refusal: words.refusal,
              ),
        ],
      ),
    );
  }

  static WorkLine? _work(Map<String, Object?>? work) {
    final message = text(work?['message']);
    if (work == null || message == null) return null;
    final steps = work['stepCount'];
    return WorkLine(
      'work:$message',
      work: message,
      state: switch (work['state']) {
        'running' => WorkState.running,
        'waiting' => WorkState.waiting,
        'done' => WorkState.done,
        'failed' => WorkState.failed,
        'stopped' => WorkState.stopped,
        _ => WorkState.unknown,
      },
      steps: steps is int ? steps : 0,
      startedAt: time(work['startedAt']),
      endedAt: time(work['endedAt']),
    );
  }

  static ChatEntry? _entry(Map<String, Object?> message, String bot) {
    final id = text(message['id']);
    final at = time(message['sentAt']);
    final body = text(message['body']) ?? '';
    if (id == null || at == null) return null;
    // Nobody typed it: an automation's instruction (ADR-0474).
    if (message['automation'] != null) return AutomationBegan(id);
    if (message['sender'] != bot) return OwnerWords(id, body);
    return BotReply(
      id,
      body,
      at: at,
      failure: _failure(message['failure']),
      from: [
        for (final source in objects(message['contentFrom']))
          if (source['attribution'] case final Map<String, Object?> service)
            ?text(service['name']),
      ],
    );
  }

  @override
  Future<void> loadOlder(String chatId) async {
    final session = _mine();
    for (final chat in _open.where((chat) => chat.id == chatId).toList()) {
      final token = chat.older;
      if (token == null || chat.olderState == More.loading) continue;
      chat.olderState = More.loading;
      _show(chat);
      try {
        final body = await ask(
          _call,
          'GET',
          apiPath(
            ['orgs', _org(chatId), 'chat', 'messages'],
            {'with': _grn(chatId), 'pageToken': token},
          ),
        );
        // The latest read may have begun the chat anew meanwhile.
        if (session != this.session() || chat.older != token) continue;
        chat
          ..held = [...objects(body['messages']), ...chat.held]
          ..older = text(body['nextPageToken'])
          ..olderState = text(body['nextPageToken']) == null
              ? More.none
              : More.there;
      } on Exception catch (error) {
        debugPrint('older chat unread: ${error.runtimeType}');
        if (session != this.session() || chat.older != token) continue;
        chat.olderState = More.failed;
      }
      _show(chat);
    }
  }

  @override
  Future<void> send(String chatId, String text) async {
    final session = _mine();
    final words = _Words(text);
    (_out[chatId] ??= []).add(words);
    _showChat(chatId);
    _queue(chatId, words, session);
  }

  @override
  Future<void> sendAgain(String chatId, String wordsId) async {
    final session = _mine();
    final words = _out[chatId]
        ?.where(
          (words) =>
              words.request == wordsId && words.failed && words.refusal == null,
        )
        .firstOrNull;
    if (words == null) return;
    words.failed = false;
    _showChat(chatId);
    _queue(chatId, words, session);
  }

  void _queue(String chatId, _Words words, int session) {
    _posting[chatId] = (_posting[chatId] ?? Future<void>.value()).then(
      (_) => _post(chatId, words, session),
    );
  }

  static WordsRefusal _refusal(String text) {
    if (utf8.encode(text).length > 32 * 1024) return WordsRefusal.tooLong;
    final control = text.runes.any(
      (r) => r < 0x20 && r != 0x09 && r != 0x0a && r != 0x0d || r == 0x7f,
    );
    return control ? WordsRefusal.control : WordsRefusal.other;
  }

  Future<void> _post(String chatId, _Words words, int session) async {
    // Words that waited for the ones before them may outlast their
    // session.
    if (session != this.session()) return;
    Map<String, Object?>? kept;
    try {
      kept = await ask(
        _call,
        'POST',
        apiPath(['orgs', _org(chatId), 'chat', 'messages']),
        {'to': _grn(chatId), 'body': words.text, 'requestId': words.request},
      );
    } on ApiRefused catch (refused) {
      debugPrint('chat not sent: ${refused.runtimeType}');
      if (refused.status == 400 || refused.status == 413) {
        words.refusal = _refusal(words.text);
      }
    } on Exception catch (error) {
      debugPrint('chat not sent: ${error.runtimeType}');
    }
    if (session != this.session()) return;
    if (kept == null) {
      words.failed = true;
    } else {
      _out[chatId]?.remove(words);
      for (final chat in _open.where((chat) => chat.id == chatId)) {
        if (chat.read && !chat.held.any((held) => held['id'] == kept!['id'])) {
          chat.held = [...chat.held, kept];
        }
      }
    }
    _showChat(chatId);
    // A refusal is explained by the chat's own read, and what was kept
    // is followed at once.
    for (final chat in _open.where((chat) => chat.id == chatId).toList()) {
      chat.ticks = 0;
      unawaited(_tick(chat));
    }
  }

  void _showChat(String chatId) {
    for (final chat in _open.where((chat) => chat.id == chatId)) {
      _show(chat);
    }
  }

  @override
  Future<void> takeBack(String chatId, String wordsId) async {
    _out[chatId]?.removeWhere(
      (words) => words.request == wordsId && words.failed,
    );
    _showChat(chatId);
  }

  /// garam's messages come whole.
  @override
  Future<void> loadRest(String chatId, String entryId) async {}

  /// The steps of the work for the message [workId], read while they
  /// are watched and until the work ends.
  @override
  Stream<List<WorkStep>> watchSteps(String chatId, String workId) {
    final session = _mine();
    // Listened to again once the lock opens, so each listener reads for
    // itself and ends for itself.
    return Stream.multi((out) {
      Timer? timer;
      var watched = true;
      Future<void> read() async {
        var ended = false;
        if (front()) {
          try {
            final body = await ask(
              _call,
              'GET',
              apiPath(['orgs', _org(chatId), 'chat', 'works', workId]),
            );
            if (session != this.session() || !watched) return;
            out.add([for (final step in objects(body['steps'])) ?_step(step)]);
            final work = body['work'];
            ended = work is Map<String, Object?> && !_inHand(work);
          } on ApiRefused catch (refused) {
            if (!watched) return;
            if (const [401, 403, 404].contains(refused.status)) {
              // Nothing of it may be read.
              out.add(const []);
              ended = true;
            } else {
              out.addError(refused);
            }
          } on ApiUnanswered catch (unanswered) {
            // Said, and asked again; what was read stands.
            if (watched) out.addError(unanswered);
          }
        }
        if (ended || session != this.session() || !watched) return;
        timer = Timer(chatEvery, () => unawaited(read()));
      }

      out.onCancel = () {
        watched = false;
        timer?.cancel();
      };
      unawaited(read());
    });
  }

  static WorkStep? _step(Map<String, Object?> step) {
    final id = text(step['id']);
    if (id == null) return null;
    final from = time(step['startedAt']);
    final to = time(step['endedAt']);
    final exit = step['exitCode'];
    return WorkStep(
      id: id,
      title:
          text(step['label']) ??
          text(step['title']) ??
          text(step['subject']) ??
          text(step['name']) ??
          text(step['tool']) ??
          text(step['kind']) ??
          id,
      state: switch (step['state']) {
        'done' => StepStatus.done,
        'failed' => StepStatus.failed,
        'cancelled' => StepStatus.cancelled,
        _ => StepStatus.running,
      },
      nested: text(step['parent']) != null,
      command: text(step['command']),
      output: _output(text(step['output']), step['outputCut']),
      exitCode: exit is int ? exit : null,
      lasted: from != null && to != null ? to.difference(from) : null,
    );
  }

  /// [output] with a mark where its middle was left out. The sheet's
  /// own line for a cut output names a PC, which a bot on a cluster has
  /// none.
  static String? _output(String? output, Object? cut) {
    if (output == null || cut is! Map) return output;
    final bytes = utf8.encode(output);
    final at = cut['at'];
    final split = at is int && at <= bytes.length ? at : bytes.length;
    String read(List<int> part) => utf8.decode(part, allowMalformed: true);
    return '${read(bytes.sublist(0, split))}\n…\n'
        '${read(bytes.sublist(split))}';
  }
}
