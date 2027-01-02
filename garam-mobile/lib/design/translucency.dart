import 'dart:async';

import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

/// Whether the see-through surfaces are drawn solid: the iPhone's Reduce
/// Transparency is on, or this phone has shown that it draws them late.
class Translucency extends ChangeNotifier {
  static const channel = MethodChannel('sh.garam.mobile/transparency');

  /// A frame whose drawing takes longer than one of 60 a second is late.
  static const late = Duration(microseconds: 16700);

  /// Of each [window] frames, [tooMany] late ones make a slow window, and
  /// [windows] slow windows in a row a slow phone. A quarter is past what
  /// a screen's opening or one stall costs, and two windows are about two
  /// seconds of scrolling.
  static const window = 60;
  static const tooMany = 15;
  static const windows = 2;

  /// How many see-through surfaces are on screen; only their frames count.
  int surfaces = 0;

  bool _reduced = false;
  bool _slow = false;
  int _frames = 0;
  int _late = 0;
  int _slowWindows = 0;

  bool get solid => _reduced || _slow;

  set reduced(bool value) {
    if (value == _reduced) return;
    _reduced = value;
    notifyListeners();
  }

  /// Once slow, solid until the app starts again, so nothing flickers.
  void drawn(Iterable<Duration> rasterTimes) {
    if (_slow || surfaces == 0) return;
    for (final time in rasterTimes) {
      if (time > late) _late++;
      if (++_frames < window) continue;
      _slowWindows = _late >= tooMany ? _slowWindows + 1 : 0;
      _frames = _late = 0;
      if (_slowWindows >= windows) {
        _slow = true;
        notifyListeners();
        return;
      }
    }
  }

  /// Follows the phone from here on. [timed] is off in a debug build, which
  /// draws every frame slowly.
  void watch({required bool ios, required bool timed}) {
    if (timed) {
      SchedulerBinding.instance.addTimingsCallback(
        (timings) => drawn([for (final t in timings) t.rasterDuration]),
      );
    }
    if (!ios) return;
    // The setting is changed outside the app, so a return reads it again.
    AppLifecycleListener(onResume: () => unawaited(read()));
    unawaited(read());
  }

  Future<void> read() async {
    reduced = await channel.invokeMethod<bool>('reduced') ?? false;
  }

  @visibleForTesting
  void reset() {
    _reduced = _slow = false;
    _frames = _late = _slowWindows = 0;
    notifyListeners();
  }
}

final translucency = Translucency();
