import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// A session's tokens as the issuer last answered them.
class Tokens {
  const Tokens({
    required this.access,
    required this.accessEnds,
    required this.refresh,
  });

  final String access;
  final DateTime accessEnds;

  /// Spent once: each refresh answers the next.
  final String refresh;
}

/// Where this phone keeps its session.
abstract interface class TokenVault {
  Future<Tokens?> read();
  Future<void> write(Tokens tokens);
  Future<void> clear();

  /// Deletes the kept session and nothing else, for storage that takes no
  /// write over it.
  Future<void> reset();

  /// The mark garam knows this phone's earlier sign-in by. It is no
  /// credential, and signing out keeps it as a browser keeps the cookie.
  /// A new install forgets it with the session.
  Future<String?> readKnown();
  Future<void> writeKnown(String known);
  Future<void> forgetKnown();

  /// The mark that a sign-out has begun and what this phone keeps of
  /// the session is still to be deleted.
  Future<bool> readLeaving();
  Future<void> writeLeaving();
  Future<void> forgetLeaving();

  /// Whether the store can be used at all. An iPhone's cannot before the
  /// first unlock after a restart.
  Future<bool> readable();
}

/// The Keychain, or storage sealed under an Android Keystore key. Neither
/// moves to another phone.
class SecureVault implements TokenVault {
  static const _storage = FlutterSecureStorage(
    // By default a failed read deletes everything. A passing fault would
    // sign the person out, so [Account] decides what is beyond reading.
    aOptions: AndroidOptions(resetOnError: false),
    iOptions: IOSOptions(
      accessibility: KeychainAccessibility.first_unlock_this_device,
    ),
  );
  static const _key = 'session';

  @override
  Future<Tokens?> read() async {
    final kept = await _storage.read(key: _key);
    if (kept == null) return null;
    final json = jsonDecode(kept) as Map<String, Object?>;
    return Tokens(
      access: json['access']! as String,
      accessEnds: DateTime.parse(json['accessEnds']! as String),
      refresh: json['refresh']! as String,
    );
  }

  @override
  Future<void> write(Tokens tokens) => _storage.write(
    key: _key,
    value: jsonEncode({
      'access': tokens.access,
      'accessEnds': tokens.accessEnds.toUtc().toIso8601String(),
      'refresh': tokens.refresh,
    }),
  );

  @override
  Future<void> clear() => _storage.delete(key: _key);

  @override
  Future<void> reset() => _storage.delete(key: _key);

  @override
  Future<String?> readKnown() => _storage.read(key: 'known');

  @override
  Future<void> writeKnown(String known) =>
      _storage.write(key: 'known', value: known);

  @override
  Future<void> forgetKnown() => _storage.delete(key: 'known');

  @override
  Future<bool> readLeaving() async =>
      await _storage.read(key: 'leaving') != null;

  @override
  Future<void> writeLeaving() => _storage.write(key: 'leaving', value: 'yes');

  @override
  Future<void> forgetLeaving() => _storage.delete(key: 'leaving');

  @override
  Future<bool> readable() async {
    try {
      await _storage.write(key: 'probe', value: 'yes');
      await _storage.delete(key: 'probe');
      return true;
    } on Exception catch (error) {
      debugPrint('key store not usable: ${error.runtimeType}');
      return false;
    }
  }
}
