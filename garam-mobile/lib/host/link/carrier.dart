/// Carries the phone's envelopes through garam (specs/remote-devices §11,
/// the routes of `/v1/me/remote`): the stream of what is sent to this
/// phone, the sending of what it says, and telling garam what was taken.
library;

import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:garam_remote/garam_remote.dart';

import '../../devices/kept_list.dart';
import '../../devices/relay.dart';
import 'events.dart';
import 'exchange.dart';
import 'peer_state.dart';

const _root = '/v1/me/remote';

/// How long a stream may say nothing. garam writes every 30 seconds.
const _quiet = Duration(seconds: 90);

/// The wait where garam has nothing for this phone as things stand:
/// another account, another list, a list that parted or no remote use.
const _aside = Duration(minutes: 15);

/// How long a stream holds before the next loss counts as the first again,
/// as on a PC.
const _steady = Duration(minutes: 1);

/// The longest wait before what did not reach garam is given again.
const _longestRetry = Duration(minutes: 5);

class Carrier {
  Carrier({
    required this.session,
    required this.call,
    required this.open,
    required this.follow,
    required Exchange Function(
      DeviceList Function() list,
      Future<void> Function(Envelope envelope) post,
      Future<void> Function() follow,
    )
    exchange,
    required this.onHeard,
    this.onLost,
    this.onPresence,
    this.onClock,
    this.onReady,
    this.quiet = _quiet,
    this.steady = _steady,
    this.now = DateTime.now,
    this._wait,
    double Function()? jitter,
  }) : _jitter = jitter ?? Random().nextDouble {
    this.exchange = exchange(() => _list!, _post, _listMoved);
    _live.add(this);
  }

  /// The carriers that may still send or take something.
  static final _live = <Carrier>{};

  /// Stops every carrier, and returns once none has a request out. What
  /// forgets the phone calls it first, so that nothing of the device that
  /// ends is sent or named to garam after it.
  static Future<void> haltAll() =>
      Future.wait([for (final carrier in _live.toList()) carrier._halt()]);

  /// Names the session that is signed in. It is another once somebody
  /// signed out or in.
  final Object Function() session;

  final ApiCall call;

  /// Opens a stream of events as the person signed in.
  final Future<Stream<List<int>>> Function(String path) open;

  /// Follows the list, which also tells garam which device this session is.
  /// garam gives a stream to that device alone.
  final Future<Followed?> Function() follow;

  /// What a PC said that may be acted on. A kept word is told after all
  /// that waited was taken, or first of all where it was left undone
  /// before, and again until this ends without throwing.
  final Future<void> Function(Heard heard) onHeard;

  /// Told that a stream holds again, ahead of what waited for it.
  final Future<void> Function()? onReady;

  /// Told whether the phone's clock is wrong against garam's.
  final void Function(bool wrong)? onClock;
  final Duration steady;
  final DateTime Function() now;

  /// What was kept of the PC [host] cannot be read, so the phone has to be
  /// connected again.
  final void Function(Hash host)? onLost;

  /// A device connected to garam or left it.
  final void Function(Hash device, bool connected)? onPresence;
  final Duration quiet;
  late final Exchange exchange;

  final Future<void> Function(Duration)? _wait;
  final double Function() _jitter;

  DeviceList? _list;

  /// The session the list was last followed in.
  Object? _session;
  StreamSubscription<ServerEvent>? _stream;
  Completer<void>? _ended;
  final _stopped = Completer<void>();
  Future<void>? _running;

  bool get _stop => _stopped.isCompleted;

  /// Ends the pause there is.
  Completer<void>? _woken;

  /// The requests that are out.
  final _out = <Future<void>>{};

  /// Set while the stream has given all that waited and holds.
  DateTime? _readySince;
  var _retrying = false;
  var _retry = const Duration(seconds: 1);

  /// Keeps a stream open until [stop], opening it again after one second at
  /// first and doubling to 30, with a random part, and after 15 minutes
  /// where garam has nothing for this phone as things stand. It ends by
  /// itself where this phone is in no list, is another device of it, or was
  /// forgotten.
  Future<void> run() => _running ??= _run();

  /// Looks again at once, as when a screen that shows the PCs is opened.
  void wake() {
    final woken = _woken;
    if (woken != null && !woken.isCompleted) woken.complete();
  }

  Future<void> stop() async {
    await _halt();
    await _running;
  }

  /// Sends and takes nothing from now on. [stop] also waits for [run],
  /// which what forgets the phone may be called from.
  Future<void> _halt() async {
    _live.remove(this);
    if (!_stop) _stopped.complete();
    final stream = _stream;
    _stream = null;
    final ended = _ended;
    if (ended != null && !ended.isCompleted) ended.complete();
    await stream?.cancel();
    await Future.wait(_out.toList());
  }

  Future<void> _run() async {
    var delay = const Duration(seconds: 1);
    while (!_stop) {
      var aside = false;
      try {
        final session = this.session();
        final followed = await follow();
        // Another device now, which another carrier serves.
        if (followed == null || followed.own != exchange.own) return;
        _list = followed.list;
        _session = session;
        // Nothing is said or heard by a list that is not garam's.
        if (followed.standing == Standing.latest ||
            followed.standing == Standing.behind) {
          // What was left undone does not wait for the stream.
          for (final host in _hosts()) {
            await _act(host);
          }
          await _follow();
        } else {
          aside = true;
        }
      } on StateForgotten {
        return;
      } on Object catch (error) {
        debugPrint('stream ended: ${error.runtimeType}');
      }
      final since = _readySince;
      _readySince = null;
      if (since != null && now().difference(since) >= steady) {
        delay = const Duration(seconds: 1);
      }
      if (_stop) return;
      if (aside) {
        await _pause(_aside);
        continue;
      }
      await _pause(delay * (1 + _jitter() / 2));
      delay = delay * 2;
      if (delay > const Duration(seconds: 30)) {
        delay = const Duration(seconds: 30);
      }
    }
  }

  Future<void> _pause(Duration time) async {
    final woken = _woken = Completer<void>();
    Timer? timer;
    final over = switch (_wait) {
      final wait? => wait(time),
      null => Future<void>(() {
        final over = Completer<void>();
        timer = Timer(time, over.complete);
        return over.future;
      }),
    };
    await Future.any([over, woken.future, _stopped.future]);
    timer?.cancel();
  }

  /// Takes one stream to its end.
  Future<void> _follow() async {
    // Stopped while the list was read: the device is not named again.
    if (_stop) return;
    final bytes = await open('$_root/devices/${exchange.own.text}/stream');
    if (!_stop) await exchange.reconnected();
    if (_stop) {
      await bytes.listen(null).cancel();
      return;
    }
    final ended = _ended = Completer<void>();
    final stream = _stream = serverEvents(bytes, quiet: quiet).listen(null);
    stream
      ..onData((event) {
        // One event is done with before the next is read.
        stream.pause(
          _on(event).catchError((Object error, StackTrace trace) {
            if (!ended.isCompleted) ended.completeError(error, trace);
          }),
        );
      })
      ..onError((Object error, StackTrace trace) {
        if (!ended.isCompleted) ended.completeError(error, trace);
      })
      ..onDone(() {
        if (!ended.isCompleted) ended.complete();
      });
    try {
      await ended.future;
    } finally {
      await stream.cancel();
    }
  }

  Future<void> _on(ServerEvent event) async {
    if (_stop) return;
    switch (event.name) {
      case 'list' || 'leaving':
        await _listMoved();
      case 'envelope' || 'ended':
        await _take(event.data);
      case 'ready':
        _readySince = now();
        final last = _arrived(event.data);
        await onReady?.call();
        for (final host in _hosts()) {
          await _act(host);
          await _ask(host, last[host] ?? 0);
          await _give(host);
        }
      case 'device':
        if (_read(event.data) case {
          'device': final String device,
          'connected': final bool connected,
        }) {
          try {
            onPresence?.call(Hash.read(device), connected);
          } on Refusal catch (refusal) {
            debugPrint('presence refused: ${refusal.reason}');
          }
        }
    }
  }

  /// The last kept number garam has of each sender, after its time was
  /// compared with the phone's.
  Map<Hash, int> _arrived(String data) {
    final last = <Hash, int>{};
    if (_read(data) case {
      'now': final String at,
      'kept': final List<Object?> kept,
    }) {
      if (DateTime.tryParse(at) case final theirs?) {
        onClock?.call(now().difference(theirs).abs() > clockTolerance);
      }
      for (final one in kept) {
        if (one case {'from': final String from, 'number': final int number}) {
          try {
            last[Hash.read(from)] = number;
          } on Refusal catch (refusal) {
            debugPrint('sender refused: ${refusal.reason}');
          }
        }
      }
    }
    return last;
  }

  Future<void> _ask(Hash host, int last) async {
    try {
      await exchange.askMissing(host, last);
    } on StateLost {
      onLost?.call(host);
    }
  }

  static Object? _read(String data) {
    try {
      return jsonDecode(data);
    } on FormatException {
      return null;
    }
  }

  Future<void> _listMoved() async {
    final session = this.session();
    final followed = await follow();
    if (followed == null ||
        followed.own != exchange.own ||
        (followed.standing != Standing.latest &&
            followed.standing != Standing.behind)) {
      throw const HttpException('the list is no longer followed');
    }
    _list = followed.list;
    _session = session;
  }

  List<Hash> _hosts() => [
    for (final device in _list!.devices)
      if (device.role.hosts && device.id != exchange.own) device.id,
  ];

  /// Tells of the words of the PC [host] that are not done. One that could
  /// not be acted on stays for the next time, and holds back no other.
  Future<void> _act(Hash host) async {
    final List<Heard> left;
    try {
      left = await exchange.unhandled(host);
    } on StateLost {
      onLost?.call(host);
      return;
    }
    for (final heard in left) {
      if (_stop) return;
      try {
        await onHeard(heard);
        await exchange.done(host, heard.word.id);
      } on StateForgotten {
        rethrow;
      } on Object catch (error) {
        debugPrint('not acted on: ${error.runtimeType}');
      }
    }
  }

  /// Gives a PC what waits for it. What garam does not take stays.
  Future<void> _give(Hash to) async {
    try {
      await exchange.flush(to);
    } on NotTaken catch (error) {
      debugPrint('not sent: ${error.cause}');
    } on RelayRefused catch (refused) {
      debugPrint('not sent: ${refused.status}');
    } on StateLost {
      onLost?.call(to);
    } on Refusal catch (refusal) {
      debugPrint('not sealed: ${refusal.reason}');
    }
  }

  /// Gives again what did not reach garam, later each time, while the
  /// stream holds. A new stream gives it by itself. [asked] is how long
  /// garam asked to be left alone.
  Future<void> _later(Duration? asked) async {
    if (_retrying || _stop || _readySince == null) return;
    _retrying = true;
    var time = _retry * (1 + _jitter() / 2);
    if (asked != null && asked > time) time = asked;
    _retry = _retry * 2;
    if (_retry > _longestRetry) _retry = _longestRetry;
    await _pause(time);
    _retrying = false;
    if (_stop || _readySince == null) return;
    try {
      for (final host in _hosts()) {
        await _give(host);
      }
    } on Object catch (error) {
      debugPrint('not given again: ${error.runtimeType}');
    }
    // Nothing failed again.
    if (!_retrying) _retry = const Duration(seconds: 1);
  }

  /// Takes one envelope and tells garam, which then deletes it. One that
  /// could not be taken for a reason that may pass is left with garam,
  /// which sends it again on the next stream.
  Future<void> _take(String data) async {
    final Envelope envelope;
    try {
      envelope = Envelope.of(_read(data));
    } on Refusal catch (refusal) {
      debugPrint('envelope refused: ${refusal.reason}');
      return;
    }
    Heard? heard;
    try {
      heard = await exchange.take(envelope);
    } on Refusal catch (refusal) {
      debugPrint('envelope refused: ${refusal.reason}');
      if (mayPass(refusal)) return;
    } on StateLost {
      // The sender is in its head, which no failed read has checked yet.
      if (_sender(envelope) case final host?) onLost?.call(host);
      return;
    }
    if (heard != null && heard.envelopeClass == EnvelopeClass.live) {
      try {
        await onHeard(heard);
      } on Object catch (error) {
        debugPrint('not acted on: ${error.runtimeType}');
      }
    }
    await _taken(envelope);
    if (_readySince != null &&
        heard != null &&
        heard.envelopeClass != EnvelopeClass.live) {
      await _act(heard.from);
    }
  }

  static Object? _head(Envelope envelope) =>
      _read(utf8.decode(envelope.head, allowMalformed: true));

  static Hash? _sender(Envelope envelope) {
    if (_head(envelope) case {'from': final String from}) {
      try {
        return Hash.read(from);
      } on Refusal {
        return null;
      }
    }
    return null;
  }

  /// Makes a request in the session the list was followed in, and none once
  /// this carrier stopped. [_halt] waits for it.
  Future<(int, Map<String, Object?>)> _request(String path, Object body) {
    if (_stop || session() != _session) {
      throw const NotTaken('the session or the device has ended');
    }
    final request = call('POST', path, body);
    late final Future<void> done;
    done = request
        .then<void>((_) {}, onError: (Object _) {})
        .whenComplete(() => _out.remove(done));
    _out.add(done);
    return request;
  }

  Future<void> _taken(Envelope envelope) async {
    if (_head(envelope) case {
      'from': final String from,
      'class': final String envelopeClass,
      'number': final int number,
      'ciphertextHash': final String hash,
    }) {
      if (_stop) return;
      final (status, _) = await _request(
        '$_root/devices/${exchange.own.text}/taken',
        {
          'envelopes': [
            {
              'from': from,
              'class': envelopeClass,
              'number': number,
              'ciphertextHash': hash,
            },
          ],
        },
      );
      // It is sent again, and then found to have been taken.
      if (status != HttpStatus.noContent) debugPrint('not told: $status');
    }
  }

  Future<void> _post(Envelope envelope) async {
    final int status;
    final Map<String, Object?> body;
    try {
      (status, body) = await _request('$_root/envelopes', {
        'envelope': envelope.json,
      });
    } on NotTaken {
      rethrow;
    } on Object {
      unawaited(_later(null));
      rethrow;
    }
    if (status == HttpStatus.created) return;
    unawaited(
      _later(switch (body['retryAfter']) {
        final int seconds => Duration(seconds: seconds),
        _ => null,
      }),
    );
    final refused = RelayRefused(status, body['reason']);
    // garam keeps no part of what it refuses. A failure of its own leaves
    // it unknown whether it has it.
    if (status >= 400 && status < 500) throw NotTaken(refused);
    throw refused;
  }
}
