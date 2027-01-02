/// The words of a Cowork page that are written and not yet saved, kept
/// locked on the phone until they are (ADR-0518). Nothing else of Cowork
/// is kept.
library;

import 'dart:async';
import 'dart:convert';

import 'package:flutter/widgets.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// What was written on one page, and what it was written over.
typedef KeptDraft = ({
  /// The page's title as it was last read, to name it by.
  String baseTitle,
  String baseBody,
  int version,
  String title,
  String body,
});

/// Where named values are kept, locked.
abstract interface class Shelf {
  Future<Map<String, String>> readAll();
  Future<void> write(String key, String value);
  Future<void> delete(String key);
}

/// The Keychain, or storage sealed under an Android Keystore key. Neither
/// moves to another phone.
class SecureShelf implements Shelf {
  const SecureShelf();

  static const _storage = FlutterSecureStorage(
    // A failed read must not delete the session kept beside the drafts.
    aOptions: AndroidOptions(resetOnError: false),
    iOptions: IOSOptions(
      accessibility: KeychainAccessibility.first_unlock_this_device,
    ),
  );

  @override
  Future<Map<String, String>> readAll() => _storage.readAll();

  @override
  Future<void> write(String key, String value) =>
      _storage.write(key: key, value: value);

  @override
  Future<void> delete(String key) => _storage.delete(key: key);
}

class DraftStore {
  DraftStore(this._shelf);

  final Shelf _shelf;

  static const _prefix = 'coworkDraft:';

  /// Counts the times everything was dropped. A slot taken before writes
  /// nothing after, so nothing of one session reaches the next.
  var _session = 0;
  Future<void> _turn = Future.value();

  /// The latest value that waits to be written, by key; null to delete.
  final _waiting = <String, String?>{};

  /// The draft of one page, for the session that stands now.
  DraftSlot slot(String org, String page) =>
      DraftSlot._(this, '$_prefix${Uri.encodeComponent(org)}/$page', _session);

  /// Every draft kept.
  Future<List<KeptDraft>> all() async {
    await _turn;
    final kept = await _shelf.readAll();
    return [
      for (final MapEntry(:key, :value) in kept.entries)
        if (key.startsWith(_prefix)) ?_read(value),
    ];
  }

  /// Drops every draft. What was to be written is not.
  Future<void> clear() {
    _session++;
    _waiting.clear();
    return _inTurn(() async {
      for (final key in (await _shelf.readAll()).keys) {
        if (key.startsWith(_prefix)) await _shelf.delete(key);
      }
    });
  }

  /// One change at a time, and only the latest of a key, as a field
  /// changes faster than the store is written.
  Future<void> _set(String key, String? value) {
    final queued = _waiting.containsKey(key);
    _waiting[key] = value;
    if (queued) return _turn;
    return _inTurn(() async {
      if (!_waiting.containsKey(key)) return;
      final latest = _waiting.remove(key);
      latest == null
          ? await _shelf.delete(key)
          : await _shelf.write(key, latest);
    });
  }

  /// A failure is the caller's, and does not stop the changes after it.
  Future<void> _inTurn(Future<void> Function() change) {
    final done = _turn.then((_) => change());
    _turn = done.catchError((Object error) {
      debugPrint('draft not kept: ${error.runtimeType}');
    });
    return _turn;
  }

  static KeptDraft? _read(String? kept) {
    if (kept == null) return null;
    try {
      if (jsonDecode(kept) case {
        'baseTitle': final String baseTitle,
        'baseBody': final String baseBody,
        'version': final int version,
        'title': final String title,
        'body': final String body,
      }) {
        return (
          baseTitle: baseTitle,
          baseBody: baseBody,
          version: version,
          title: title,
          body: body,
        );
      }
    } on FormatException {
      // Written by nothing this build knows.
    }
    return null;
  }
}

class DraftSlot {
  const DraftSlot._(this._store, this._key, this._session);

  final DraftStore _store;
  final String _key;
  final int _session;

  bool get _stands => _session == _store._session;

  Future<KeptDraft?> read() async {
    await _store._turn;
    if (!_stands) return null;
    final kept = await _store._shelf.readAll();
    return _stands ? DraftStore._read(kept[_key]) : null;
  }

  Future<void> write(KeptDraft draft) => _stands
      ? _store._set(
          _key,
          jsonEncode({
            'baseTitle': draft.baseTitle,
            'baseBody': draft.baseBody,
            'version': draft.version,
            'title': draft.title,
            'body': draft.body,
          }),
        )
      : Future.value();

  Future<void> drop() => _stands ? _store._set(_key, null) : Future.value();
}

/// Gives the screens the drafts of this phone.
class Drafts extends InheritedWidget {
  const Drafts({super.key, required this.store, required super.child});

  /// Null where this build keeps none.
  final DraftStore? store;

  static DraftStore? of(BuildContext context) =>
      context.getInheritedWidgetOfExactType<Drafts>()?.store;

  @override
  bool updateShouldNotify(Drafts old) => store != old.store;
}
