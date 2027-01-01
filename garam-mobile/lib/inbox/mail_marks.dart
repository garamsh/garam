/// What the person did with the rows of organizations' mail. garam keeps
/// no mark for them, so this phone does, until the sign-out.
library;

import 'dart:convert';

import 'package:shared_preferences/shared_preferences.dart';

import '../api/garam_api.dart';

class MailMark {
  const MailMark({this.read = false, this.done = false, this.later});

  final bool read, done;
  final DateTime? later;
}

class MailMarks {
  const MailMarks();

  static const _key = 'orgMailMarks';

  /// Changes are made one at a time, so none overwrites another.
  static Future<void> _turn = Future.value();

  Future<Map<String, MailMark>> read() async {
    final kept = await SharedPreferencesAsync().getString(_key);
    return {
      for (final MapEntry(:key, :value) in _decode(kept).entries)
        if (value case final Map<String, Object?> mark)
          key: MailMark(
            read: mark['read'] == true,
            done: mark['done'] == true,
            later: time(mark['later']),
          ),
    };
  }

  /// Marks the rows [ids]. An empty [later] takes the putting off back.
  Future<void> mark(List<String> ids, Map<String, Object> mark) =>
      _inTurn(() async {
        final preferences = SharedPreferencesAsync();
        final all = _decode(await preferences.getString(_key));
        for (final id in ids) {
          all[id] = {
            if (all[id] case final Map<String, Object?> was) ...was,
            ...mark,
          };
        }
        await preferences.setString(_key, jsonEncode(all));
      });

  Future<void> clear() => _inTurn(() => SharedPreferencesAsync().remove(_key));

  static Future<void> _inTurn(Future<void> Function() change) {
    final done = _turn.then((_) => change());
    _turn = done.catchError((Object _) {});
    return done;
  }

  static Map<String, Object?> _decode(String? kept) {
    try {
      if (jsonDecode(kept ?? '{}') case final Map<String, Object?> all) {
        return all;
      }
    } on FormatException {
      // Written by nothing this build knows: the rows are unmarked.
    }
    return {};
  }
}
