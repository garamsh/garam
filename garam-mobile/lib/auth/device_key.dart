import 'package:flutter/services.dart';

/// The P-256 key this phone proves its session with (ADR-0370). Its
/// private half never leaves the phone's key store.
abstract interface class DeviceKey {
  /// Makes the key where there is none, and answers its public point,
  /// uncompressed: 0x04, x, y.
  Future<Uint8List> publicPoint();

  /// Signs [message] with ECDSA over SHA-256, in DER.
  Future<Uint8List> sign(Uint8List message);

  Future<void> delete();
}

/// The key in the Secure Enclave or the Android Keystore
/// (DeviceKey.swift, DeviceKey.kt).
class HardwareKey implements DeviceKey {
  static const channel = MethodChannel('sh.garam.mobile/key');

  @override
  Future<Uint8List> publicPoint() async =>
      (await channel.invokeMethod<Uint8List>('publicPoint'))!;

  @override
  Future<Uint8List> sign(Uint8List message) async =>
      (await channel.invokeMethod<Uint8List>('sign', message))!;

  @override
  Future<void> delete() => channel.invokeMethod<void>('delete');
}
