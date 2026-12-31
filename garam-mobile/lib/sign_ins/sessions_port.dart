/// One session of the account: a device it is signed in on.
class SignedInDevice {
  const SignedInDevice({
    required this.id,
    required this.createdAt,
    this.browser = false,
    this.name = '',
    this.usedAt,
    this.current = false,
  });

  final String id;

  /// Whether it is a browser's, and not an app's or a terminal's.
  final bool browser;

  /// What the device said it is, empty where it said nothing.
  final String name;
  final DateTime createdAt;

  /// When an app's session was last renewed, null for others.
  final DateTime? usedAt;

  /// Whether it is this phone's.
  final bool current;
}

/// garam did not say, or did not do what was asked.
class SessionsFailed implements Exception {
  const SessionsFailed();

  @override
  String toString() => 'SessionsFailed';
}

/// The devices the person signed in is signed in on.
abstract interface class SessionsPort {
  /// The newest first. Throws [SessionsFailed].
  Future<List<SignedInDevice>> signedInDevices();

  /// Signs one other device out, one already gone being what was asked
  /// for. Throws [SessionsFailed].
  Future<void> signOutDevice(String id);
}
