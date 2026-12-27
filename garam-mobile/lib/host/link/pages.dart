/// One chat put together from a PC's `chat.page` words
/// (`specs/remote-devices` §10.4).
library;

import 'package:garam_remote/garam_remote.dart' show Json, RandomId;

import '../chat.dart';

class ChatPages {
  /// The items by their IDs, a line under its place.
  final _items = <String, Json>{};

  /// Every item with a change up to this one is held. Null until the latest
  /// page came.
  int? held;

  /// The `chat.get` whose answer is awaited.
  RandomId? _asked;

  /// Set while what changed after [held] comes page by page.
  var _behind = false;

  /// The `after` of the next `chat.get`, null for the latest page.
  void asked(RandomId id) {
    _asked = id;
    _behind = held != null;
  }

  /// Takes a page. It returns true where more of what changed is to be
  /// asked for.
  bool take(Json page, {RandomId? answers}) {
    var highest = 0;
    for (final item in (page['items']! as List<Object?>).cast<Json>()) {
      final id = item['id'] as String? ?? 'line ${item['place']}';
      final change = item['change']! as int;
      if (change > highest) highest = change;
      final old = _items[id];
      if (old == null || (old['change']! as int) <= change) _items[id] = item;
    }
    for (final id in page['gone'] as List<Object?>? ?? const []) {
      _items.remove(id);
    }
    final change = page['change']! as int;
    if (answers != null && answers.text == _asked?.text) {
      _asked = null;
      // More of a latest page is what came before it.
      if (_behind && page['more']! as bool) {
        held = highest;
        return true;
      }
      _behind = false;
      held = change;
    } else if (held != null && !_behind && change > held!) {
      held = change;
    }
    return false;
  }

  /// The IDs of the owner's words the items are of.
  Set<String> get sent => {
    for (final item in _items.values)
      if (item['sentId'] case final String id) id,
  };

  /// The oldest first.
  List<ChatEntry> get entries {
    final items = _items.entries.toList()
      ..sort(
        (a, b) =>
            (a.value['place']! as int).compareTo(b.value['place']! as int),
      );
    return [
      for (final MapEntry(key: id, value: item) in items) _entry(id, item),
    ];
  }

  static ChatEntry _entry(String id, Json item) {
    if (item['line'] != null) return StaysOnHost(id);
    // A text that was cut shows that it goes on.
    final text = '${item['text']}${item['textBytes'] == null ? '' : '…'}';
    if (item['from'] == 'owner') {
      return OwnerWords(
        id,
        text,
        delivery: item['state'] == 'taken_back'
            ? Delivery.takenBack
            : Delivery.received,
      );
    }
    return BotReply(
      id,
      text,
      at: DateTime.fromMillisecondsSinceEpoch(item['at']! as int),
    );
  }
}
