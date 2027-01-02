import 'package:flutter/foundation.dart';

/// What the app lock asks of the phone (ADR-0457 decision 24, ADR-0512).
abstract interface class LockPort implements Listenable {
  /// Whether the phone has a screen lock of its own.
  Future<bool> hasScreenLock();

  /// Asks for the face, the finger or the phone's code, saying [reason].
  /// False where the person did not give it.
  Future<bool> unlock(String reason);

  /// Whether the app lock is on, which it is once turned on (ADR-0512).
  Future<bool> isOn();

  Future<void> setOn(bool on);

  /// While [concealed], the phone keeps no picture of the app, lock on or
  /// off.
  Future<void> conceal(bool concealed);
}
