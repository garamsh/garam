/// Has garam wake this phone as a message arrives (ADR-0447 §7), only
/// once its owner said so, and no longer once they are off, the phone is
/// in no list or nobody is signed in.
library;

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:garam_remote/garam_remote.dart';

import '../devices/relay.dart';
import 'notices_port.dart';

/// The system's side of notifications.
abstract interface class PushSystem {
  /// `never` in a build that sends none, else `allowed` or `off` as the
  /// phone's settings say.
  Future<String> may();

  /// Whether the system asks for them itself, as an iPhone does and Android
  /// from 13.
  Future<bool> prompts();

  /// Shows that prompt, and says whether they were allowed.
  Future<bool> ask();

  /// The token the phone is woken by, or null.
  Future<String?> start();

  /// Deletes the token and what was made to get it.
  Future<void> stop();

  Future<void> openSettings();
}

/// The phone's half: android/app/src/remote/kotlin/sh/garam/mobile/Push.kt
/// and ios/Runner/Push.swift.
class NativePush implements PushSystem {
  const NativePush();

  static const channel = MethodChannel('sh.garam.mobile/push');

  @override
  Future<String> may() async =>
      await channel.invokeMethod<String>('may') ?? 'never';

  @override
  Future<bool> prompts() async =>
      await channel.invokeMethod<bool>('prompts') ?? false;

  @override
  Future<bool> ask() async => await channel.invokeMethod<bool>('ask') ?? false;

  @override
  Future<String?> start() => channel.invokeMethod<String>('start');

  @override
  Future<void> stop() => channel.invokeMethod<bool>('stop');

  @override
  Future<void> openSettings() => channel.invokeMethod<bool>('settings');
}

/// What the person last chose, kept on the phone. `asked` is a system
/// prompt that was not allowed.
enum PushChoice { on, off, asked }

class PhonePush extends ChangeNotifier implements NoticesPort {
  PhonePush({
    required this.relay,
    required this.system,
    required this.platform,
    required this.chosen,
    required this.keep,
    required this.language,
  });

  final Relay relay;
  final PushSystem system;

  /// `ios` or `android`.
  final String platform;

  final Future<PushChoice?> Function() chosen;

  /// Null removes what was kept.
  final Future<void> Function(PushChoice? choice) keep;

  /// `ko` or `en`.
  final String Function() language;

  /// This phone in its list, null while it is in none.
  Hash? _own;
  String _may = 'never';
  var _prompts = false;
  PushChoice? _choice;

  /// What garam was last told, so that it is not told again.
  String? _told;
  Future<void> _turn = Future.value();

  bool get _blocked => _may == 'off' && (!_prompts || _choice != null);

  /// Where the system asks, its permission is the person's word.
  bool get _wanted =>
      _may == 'allowed' &&
      (_prompts ? _choice != PushChoice.off : _choice == PushChoice.on);

  @override
  Notices? get state {
    if (_own == null || _may == 'never') return null;
    if (_blocked) return Notices.blocked;
    return _wanted ? Notices.on : Notices.off;
  }

  @override
  bool get due =>
      _own != null && _choice == null && _may == (_prompts ? 'off' : 'allowed');

  @override
  bool get prompts => _prompts;

  /// The phone is in a list as [own].
  Future<void> linked(Hash own) => _inTurn(() async {
    _own = own;
    await _read();
    await _set();
  });

  /// Signed out, or in no list. garam deleted its token by itself. Once
  /// signed out, the next person has not said yes; a no stays.
  Future<void> out({bool signedOut = false}) => _inTurn(() async {
    final was = _own;
    _own = null;
    _told = null;
    if (was != null) notifyListeners();
    if (signedOut && await chosen() != PushChoice.off) await keep(null);
    await system.stop();
  });

  @override
  Future<void> turn(bool on) async {
    var allowed = true;
    if (on && _prompts && _choice == null && _may == 'off') {
      allowed = await system.ask();
    }
    final choice = !on
        ? PushChoice.off
        : allowed
        ? PushChoice.on
        : PushChoice.asked;
    await keep(choice);
    await _inTurn(() async {
      await _read();
      await _set();
    });
  }

  @override
  Future<void> openSettings() => system.openSettings();

  @override
  Future<void> refresh() => _inTurn(() async {
    await _read();
    await _set();
  });

  Future<void> _read() async {
    _may = await system.may();
    _prompts = await system.prompts();
    _choice = await chosen();
    notifyListeners();
  }

  /// Makes the token here and at garam what [state] says.
  Future<void> _set() async {
    final own = _own;
    if (own == null || _may == 'never') return;
    if (!_wanted) {
      await system.stop();
      // Nothing was ever told of a phone whose owner said nothing.
      if (_choice == null || _told == _off) return;
      await relay.dropPushToken(own);
      _told = _off;
      return;
    }
    final token = await system.start();
    if (token == null) return;
    final words = language();
    final telling = '${own.text} $words $token';
    if (_told == telling) return;
    await relay.givePushToken(
      own,
      platform: platform,
      token: token,
      language: words,
    );
    _told = telling;
  }

  static const _off = 'off';

  Future<void> _inTurn(Future<void> Function() change) =>
      _turn = _turn.then((_) async {
        try {
          await change();
        } on Exception catch (error) {
          // Tried again as the PCs are next reached.
          debugPrint('push not set: ${error.runtimeType}');
        }
      });
}
