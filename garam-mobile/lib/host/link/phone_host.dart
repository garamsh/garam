/// The owner's PCs as this phone reaches them through garam, for as long
/// as somebody is signed in and the phone is in that account's list
/// (specs/remote-devices §8 to §11).
library;

import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:garam_remote/garam_remote.dart' hide Refusal, SendButton;

import '../../devices/kept_list.dart';
import '../../devices/relay.dart';
import '../../notices/phone_push.dart';
import '../host_port.dart';
import 'carrier.dart';
import 'exchange.dart';
import 'peer_state.dart';
import 'views.dart';

/// How long a phone that has no PC to reach waits to look again.
const _look = Duration(seconds: 30);

/// The wait where the list is not one this phone is served by: another
/// account, another list, a list that parted or no remote use.
const _aside = Duration(minutes: 15);

/// The longest wait after garam asked to be left alone or failed.
const _longest = Duration(minutes: 5);

/// The keys of the account signed in, as the system keeps them.
typedef HostKeys = ({
  Future<SigningKey> Function(String account) identity,
  Future<AgreementKey> Function(String account, int number) receiving,

  /// Asks for the person at each signature, naming what [button] does and
  /// who is sent to.
  Future<SigningKey> Function(
    String account,
    String recipient,
    SendButton button,
  )
  approval,
});

class PhoneHost implements HostPort {
  PhoneHost({
    required this.changes,
    required this.session,
    required this.signedIn,
    required this.call,
    required this.open,
    required this.follow,
    required this.kept,
    required this.connected,
    required this.keys,
    required this.store,
    this.push,
    this.now = DateTime.now,
    this.look = _look,
  }) {
    _views = HostViews(
      say: (host, name, data, {id}) =>
          _linked.say(host, name, data: data, id: id),
      write: (host, name, {data}) => _linked.write(host, name, data: data),
      waiting: (host) => _linked.waiting(host),
      approvalKey: (recipient, button) =>
          keys.approval(_account!, recipient, button),
      now: now,
    );
    changes.addListener(_moved);
  }

  /// Tells as somebody signs in or out.
  final Listenable changes;

  /// Another number once somebody signed out or in.
  final int Function() session;
  final bool? Function() signedIn;
  final ApiCall call;
  final Future<Stream<List<int>>> Function(String path) open;

  /// As [ListFollower.follow].
  final Future<Followed?> Function() follow;

  /// As [ListFollower.held], read without garam.
  final Future<Followed?> Function() kept;

  /// The IDs of the account's devices that are connected to garam.
  final Future<Set<String>> Function() connected;
  final HostKeys keys;
  final PeerStore store;

  /// Null where this phone is never woken.
  final PhonePush? push;
  final DateTime Function() now;
  final Duration look;

  late final HostViews _views;

  Carrier? _carrier;
  String? _account;
  var _served = 0;
  var _hosts = <Hash>[];
  var _woken = Completer<void>();
  var _disposed = false;

  Exchange get _linked =>
      _carrier?.exchange ?? (throw StateError('no PC is reached'));

  /// Reaches the PCs whenever there are any, until [dispose].
  Future<void> run() async {
    var back = look;
    while (!_disposed) {
      _woken = Completer<void>();
      var wait = look;
      if (signedIn() ?? false) {
        final session = this.session();
        try {
          final served = await _serve();
          wait = served ? look : _aside;
          back = look;
          _drop();
        } on Object catch (error) {
          debugPrint('PCs not reached: ${error.runtimeType}');
          _drop();
          if (error case RelayRefused(:final status, :final retryAfter)
              when status == HttpStatus.tooManyRequests ||
                  status >= HttpStatus.internalServerError) {
            wait = retryAfter != null && retryAfter > back ? retryAfter : back;
            back = back * 2 > _longest ? _longest : back * 2;
          }
          await _offline(session);
        }
      }
      // Signed out: nothing wakes this phone.
      if (signedIn() == false) unawaited(push?.out(signedOut: true));
      if (_disposed) return;
      final over = Completer<void>();
      final timer = Timer(wait, over.complete);
      await Future.any([over.future, _woken.future]);
      timer.cancel();
    }
  }

  /// Where garam is not reached, the kept list says whether the phone is
  /// connected and to what.
  Future<void> _offline(int session) async {
    try {
      final held = await kept();
      if (_disposed || session != this.session()) return;
      if (held == null) {
        _views.none();
      } else if (_serves(held)) {
        _pcs(held);
        unawaited(push?.linked(held.own));
      }
    } on Object catch (error) {
      debugPrint('kept list not read: ${error.runtimeType}');
    }
  }

  /// Looks again now, as once the phone was linked.
  void wake() {
    if (!_woken.isCompleted) _woken.complete();
    _carrier?.wake();
  }

  Future<void> dispose() async {
    _disposed = true;
    changes.removeListener(_moved);
    wake();
    await _carrier?.stop();
    _drop();
  }

  void _moved() {
    if (session() != _served || !(signedIn() ?? false)) {
      final carrier = _carrier;
      // At once, so nothing of another session's stays on the screen.
      _drop();
      _views.forget();
      if (carrier != null) unawaited(carrier.stop());
    }
    wake();
  }

  void _drop() {
    _carrier = null;
    _account = null;
    _hosts = [];
    _views.clear();
  }

  /// A list that is another's, or parted, is neither shown nor sent by.
  static bool _serves(Followed followed) =>
      followed.standing == Standing.latest ||
      followed.standing == Standing.behind;

  /// Serves the PCs until there is no more to serve them by. False where
  /// the list is not one this phone is served by.
  Future<bool> _serve() async {
    final served = _served = session();
    bool over() => _disposed || served != session();
    final followed = await follow();
    if (over()) return true;
    if (followed == null) {
      _views.none();
      // In no list, or no longer in it.
      unawaited(push?.out());
      return true;
    }
    if (!_serves(followed)) {
      _views.none(otherList: followed.standing == Standing.otherList);
      return false;
    }
    final account = followed.list.account;
    final own = followed.own;
    unawaited(push?.linked(own));
    final self = followed.list.device(own)!;
    final receiving = <(int, int), AgreementKey>{};
    for (final key in KeyDocument.read(self.keyDocument, account, self).keys) {
      final held = await keys.receiving(account, key.number);
      for (final suite in key.suites) {
        receiving[(key.number, suite)] = held;
      }
    }
    final identity = await keys.identity(account);
    // Signed out while the keys were read.
    if (over()) return true;
    _account = account;
    var serves = true;
    late final Carrier carrier;
    carrier = _carrier = Carrier(
      session: session,
      call: call,
      open: open,
      follow: () async {
        final next = await follow();
        if (over() || !identical(carrier, _carrier)) return next;
        if (next != null && _serves(next)) {
          _pcs(next);
        } else {
          // Before the carrier ends, so that nothing is left to press.
          serves = next == null;
          _hosts = [];
          _views.none(otherList: next?.standing == Standing.otherList);
        }
        return next;
      },
      exchange: (list, post, follow) => Exchange(
        account: account,
        own: own,
        list: list,
        identity: identity,
        receiving: (number, suite) => receiving[(number, suite)],
        store: store,
        now: () => now().millisecondsSinceEpoch,
        post: post,
        follow: follow,
        onEnded: (to, word, {required mayHaveArrived}) =>
            _views.ended(to, word),
        onSend: _views.offered,
      ),
      onHeard: (heard) async => _views.heard(heard),
      onPresence: _views.presence,
      onLost: _views.lost,
      onReady: () => _ready(carrier, served),
      now: now,
    );
    await carrier.run();
    return serves;
  }

  void _pcs(Followed followed) {
    final pcs = {
      for (final device in followed.list.devices)
        if (device.role.hosts && device.id != followed.own)
          device.id: device.name,
    };
    _hosts = pcs.keys.toList();
    _views.pcs(pcs);
  }

  /// What came and went while there was no stream is read anew.
  Future<void> _ready(Carrier carrier, int served) async {
    bool over() => !identical(carrier, _carrier) || served != session();
    try {
      final there = await connected();
      if (over()) return;
      for (final host in _hosts) {
        _views.presence(host, there.contains(host.text));
      }
    } on Exception catch (error) {
      debugPrint('connections not read: ${error.runtimeType}');
    }
    if (!over()) _views.connected();
  }

  @override
  Stream<ChatList> watchChats() => _views.watchChats();

  @override
  Stream<Chat> watchChat(String chatId) => _views.watchChat(chatId);

  @override
  Stream<List<WorkStep>> watchSteps(String chatId, String workId) =>
      _views.watchSteps(chatId, workId);

  @override
  Stream<Home> watchHome() => _views.watchHome();

  @override
  Future<void> loadOlder(String chatId) => _views.loadOlder(chatId);

  @override
  Future<void> loadRest(String chatId, String entryId) =>
      _views.loadRest(chatId, entryId);

  @override
  Future<void> send(String chatId, String text) => _views.send(chatId, text);

  @override
  Future<void> takeBack(String chatId, String wordsId) =>
      _views.takeBack(chatId, wordsId);

  @override
  Future<void> sendAgain(String chatId, String wordsId) =>
      _views.sendAgain(chatId, wordsId);

  @override
  Future<void> answer(String cardId, String digest, String pick) =>
      _views.answer(cardId, digest, pick);

  @override
  Future<void> takeBackAnswer(String cardId) => _views.takeBackAnswer(cardId);

  @override
  Future<SendValue> openSend(String cardId) => _views.openSend(cardId);

  @override
  Future<void> answerSend(
    SendValue value,
    SendButton button, {
    required bool Function() stands,
  }) => _views.answerSend(value, button, stands: stands);
}
