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

class Carrier {
  Carrier({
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
    this.quiet = _quiet,
    this._wait,
    double Function()? jitter,
  }) : _jitter = jitter ?? Random().nextDouble {
    this.exchange = exchange(() => _list!, _post, _listMoved);
  }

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
  Hash? _own;

  /// Whether this stream has given all that waited.
  var _ready = false;
  StreamSubscription<ServerEvent>? _stream;
  Completer<void>? _ended;
  final _stopped = Completer<void>();
  Future<void>? _running;

  bool get _stop => _stopped.isCompleted;

  /// Keeps a stream open until [stop], opening it again after one second at
  /// first and doubling to 30, with a random part. It ends by itself where
  /// this phone is in no list, or the phone was forgotten.
  Future<void> run() => _running ??= _run();

  Future<void> stop() async {
    if (!_stop) _stopped.complete();
    await _stream?.cancel();
    _stream = null;
    final ended = _ended;
    if (ended != null && !ended.isCompleted) ended.complete();
    await _running;
  }

  Future<void> _run() async {
    var delay = const Duration(seconds: 1);
    while (!_stop) {
      try {
        final followed = await follow();
        if (followed == null) return;
        _list = followed.list;
        _own = followed.own;
        // Nothing is said or heard by a list that is not garam's.
        if (followed.standing == Standing.latest ||
            followed.standing == Standing.behind) {
          // What was left undone does not wait for the stream.
          for (final host in _hosts()) {
            await _act(host);
          }
          await _follow(() => delay = const Duration(seconds: 1));
        }
      } on StateForgotten {
        return;
      } on Exception catch (error) {
        debugPrint('stream ended: ${error.runtimeType}');
      }
      if (_stop) return;
      await _pause(delay * (1 + _jitter() / 2));
      delay = delay * 2;
      if (delay > const Duration(seconds: 30)) {
        delay = const Duration(seconds: 30);
      }
    }
  }

  Future<void> _pause(Duration time) async {
    if (_wait case final wait?) return wait(time);
    final over = Completer<void>();
    final timer = Timer(time, over.complete);
    await Future.any([over.future, _stopped.future]);
    timer.cancel();
  }

  /// Takes one stream to its end. [opened] is told once garam has sent all
  /// that waited.
  Future<void> _follow(void Function() opened) async {
    final bytes = await open('$_root/devices/${_own!.text}/stream');
    if (_stop) {
      await bytes.listen(null).cancel();
      return;
    }
    _ready = false;
    await exchange.reconnected();
    final ended = _ended = Completer<void>();
    final stream = _stream = serverEvents(bytes, quiet: quiet).listen(null);
    stream
      ..onData((event) {
        // One event is done with before the next is read.
        stream.pause(
          _on(event, opened).catchError((Object error, StackTrace trace) {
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

  Future<void> _on(ServerEvent event, void Function() opened) async {
    if (_stop) return;
    switch (event.name) {
      case 'list' || 'leaving':
        await _listMoved();
      case 'envelope' || 'ended':
        await _take(event.data);
      case 'ready':
        opened();
        _ready = true;
        for (final host in _hosts()) {
          await _act(host);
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

  static Object? _read(String data) {
    try {
      return jsonDecode(data);
    } on FormatException {
      return null;
    }
  }

  Future<void> _listMoved() async {
    final followed = await follow();
    if (followed == null ||
        (followed.standing != Standing.latest &&
            followed.standing != Standing.behind)) {
      throw const HttpException('the list is no longer followed');
    }
    _list = followed.list;
  }

  List<Hash> _hosts() => [
    for (final device in _list!.devices)
      if (device.role.hosts && device.id != _own) device.id,
  ];

  /// Tells of the kept words of the PC [host] that are not done. One that
  /// could not be acted on stays, with those after it, for the next time,
  /// and holds back no stream.
  Future<void> _act(Hash host) async {
    try {
      for (final heard in await exchange.unhandled(host)) {
        await onHeard(heard);
        await exchange.done(host, heard.word.id);
      }
    } on StateLost {
      onLost?.call(host);
    } on StateForgotten {
      rethrow;
    } on Exception catch (error) {
      debugPrint('not acted on: ${error.runtimeType}');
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
    if (heard != null && heard.envelopeClass != EnvelopeClass.kept) {
      await onHeard(heard);
    }
    await _taken(envelope);
    if (_ready && heard?.envelopeClass == EnvelopeClass.kept) {
      await _act(heard!.from);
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

  Future<void> _taken(Envelope envelope) async {
    if (_head(envelope) case {
      'from': final String from,
      'class': final String envelopeClass,
      'number': final int number,
      'ciphertextHash': final String hash,
    }) {
      final (status, _) = await call(
        'POST',
        '$_root/devices/${_own!.text}/taken',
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
    final (status, body) = await call('POST', '$_root/envelopes', {
      'envelope': envelope.json,
    });
    if (status == HttpStatus.created) return;
    final refused = RelayRefused(status, body['reason']);
    // garam keeps no part of what it refuses. A failure of its own leaves
    // it unknown whether it has it.
    if (status >= 400 && status < 500) throw NotTaken(refused);
    throw refused;
  }
}
