import 'dart:typed_data';

import 'boringssl.dart';
import 'codec.dart';
import 'document.dart';
import 'key_document.dart';
import 'refusal.dart';

/// What a device is.
extension type const Kind(String name) {
  static const pc = Kind('pc');
  static const phone = Kind('phone');
  static const browser = Kind('browser');
}

/// Which side of the talk a device takes.
extension type const Role(String name) {
  static const host = Role('host');
  static const viewer = Role('viewer');
  static const both = Role('both');

  /// Whether a device of the role runs bots for the others.
  bool get hosts => this == host || this == both;

  /// Whether a device of the role asks a host.
  bool get views => this == viewer || this == both;
}

/// The public part of the key a person unlocks to approve.
final class ApprovalKey {
  /// A P-256 key that is no passkey, as a phone and a PC have it.
  ApprovalKey.p256(this.key)
    : algorithm = 'p256',
      credential = null,
      origin = null,
      rpId = null;

  ApprovalKey._read(Members members)
    : algorithm = members.text('alg'),
      credential = members.maybe('credential', members.bytes),
      key = members.bytes('key'),
      origin = members.maybe('origin', members.text),
      rpId = members.maybe('rpId', members.text);

  /// `p256`, or for a passkey `webauthn-es256` or `webauthn-rs256`.
  final String algorithm;

  /// An uncompressed point, or a passkey's SubjectPublicKeyInfo.
  final Uint8List key;

  /// A passkey's.
  final Uint8List? credential;
  final String? origin, rpId;

  Json get json => {
    'alg': algorithm,
    if (credential case final credential?) 'credential': toBase64(credential),
    'key': toBase64(key),
    'origin': ?origin,
    'rpId': ?rpId,
  };

  /// Whether this is a key that may sign the list.
  bool get signsEntries =>
      algorithm == 'p256' &&
      credential == null &&
      origin == null &&
      rpId == null &&
      isP256Point(key);

  bool get _isPasskey {
    final credential = this.credential;
    if (credential == null || credential.length > 1023) return false;
    if (origin == null || rpId == null) return false;
    return switch (passkeyKind(key)) {
      PasskeyKind.es256 => algorithm == 'webauthn-es256',
      PasskeyKind.rs256 => algorithm == 'webauthn-rs256',
      null => false,
    };
  }
}

/// What the others know a device by. It is changed only by approving the
/// device anew, with new keys.
final class Device {
  Device({
    required this.approvalKey,
    required this.identityKey,
    required this.keyDocument,
    required this.kind,
    required this.name,
    required this.role,
    required List<int> suites,
  }) : suites = List.unmodifiable(suites);

  Device._read(Members members)
    : approvalKey = members.maybe(
        'approvalKey',
        (name) => Members.all(members.value(name), ApprovalKey._read),
      ),
      identityKey = members.bytes('identityKey'),
      keyDocument = Signed.inside(members.value('keyDocument')),
      kind = Kind(members.text('kind')),
      name = members.text('name'),
      role = Role(members.text('role')),
      suites = members.list('suites', readInteger);

  static Device of(Object? value) => Members.all(value, Device._read);

  /// Null only for a browser without a passkey.
  final ApprovalKey? approvalKey;
  final Uint8List identityKey;
  final Signed keyDocument;
  final Kind kind;
  final String name;
  final Role role;
  final List<int> suites;

  Json get json => {
    if (approvalKey case final key?) 'approvalKey': key.json,
    'identityKey': toBase64(identityKey),
    'keyDocument': keyDocument.json,
    'kind': kind.name,
    'name': name,
    'role': role.name,
    'suites': suites,
  };

  /// The hash of the identity key.
  late final Hash id = Purpose.deviceId.hash([identityKey]);

  /// Refuses a device that breaks a rule of its kind, with its first key
  /// document among them.
  void check(String account) {
    final signs = approvalKey?.signsEntries ?? false;
    final keeps = switch (kind) {
      Kind.pc => (role.hosts || role.views) && signs,
      Kind.phone => role == Role.viewer && signs,
      Kind.browser => role == Role.viewer && (approvalKey?._isPasskey ?? true),
      _ => false,
    };
    if (!keeps ||
        !isP256Point(identityKey) ||
        !validName(name) ||
        suites.isEmpty ||
        suites.length > 8 ||
        suites.toSet().length != suites.length ||
        suites.contains(0) ||
        role.hosts && !suites.toSet().containsAll(const [1, 2])) {
      throw Refusal.device;
    }
    try {
      KeyDocument.read(keyDocument, account, this);
    } on Refusal {
      throw Refusal.device;
    }
  }
}
