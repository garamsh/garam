import 'dart:convert';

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
}

/// The Keychain, or storage sealed under an Android Keystore key. Neither
/// moves to another phone.
class SecureVault implements TokenVault {
  static const _storage = FlutterSecureStorage(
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
}
