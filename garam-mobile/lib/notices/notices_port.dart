/// Whether this phone is told that a message came.
library;

import 'package:flutter/foundation.dart';

/// `blocked` where only the phone's own settings can turn them on.
enum Notices { on, off, blocked }

abstract interface class NoticesPort implements Listenable {
  /// Null until the phone is connected, and where none are ever sent.
  Notices? get state;

  /// Whether the person is to be asked now.
  bool get due;

  /// Whether the system has a prompt of its own, which then does the
  /// asking.
  bool get prompts;

  /// The person's answer, from the ask or the settings.
  Future<void> turn(bool on);

  Future<void> openSettings();

  /// Reads the phone's settings again, as the app comes back to them.
  Future<void> refresh();
}
