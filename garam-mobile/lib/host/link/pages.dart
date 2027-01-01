/// One chat put together from a PC's `chat.page` words
/// (`specs/remote-devices` §10.4).
library;

import 'dart:convert';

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

  /// The lowest place up to which nothing is missing, null once the chat
  /// is held from its first item. An item below it, as a change of an old
  /// one brings, is not shown, so that no gap is.
  int? _floor;

  /// The `chat.get` of what is before [_floor] that is awaited.
  RandomId? _askedOlder;
  var older = More.none;

  /// The place before which the next older page is, null where none is.
  int? get before => _floor;

  void askedForOlder(RandomId id) => _askedOlder = id;

  /// The text read on of the items that were cut, by their IDs.
  final _rest = <String, String>{};
  final _reading = <String, More>{};

  /// The byte from which the item [id] is to be read on, null where
  /// nothing of it is missing.
  int? from(String id) {
    final item = _items[id];
    final size = item?['textBytes'] as int?;
    if (size == null) return null;
    final held = utf8.encode('${item!['text']}${_rest[id] ?? ''}').length;
    return held < size ? held : null;
  }

  /// How reading on the item [id] goes.
  void rest(String id, More state) => _reading[id] = state;
  More? restOf(String id) => _reading[id];

  /// Takes a `message.part`. It returns true where it is to be read on.
  bool takePart(Json part) {
    final id = part['message']! as String;
    final at = from(id);
    final text = part['text']! as String;
    // One that does not go on where the held text ends is dropped.
    if (_reading[id] != More.loading || at != part['from'] || text.isEmpty) {
      return false;
    }
    _rest[id] = '${_rest[id] ?? ''}$text';
    if (from(id) != null) return true;
    _reading.remove(id);
    return false;
  }

  /// The `after` of the next `chat.get`, null for the latest page.
  void asked(RandomId id) {
    _asked = id;
    _behind = held != null;
  }

  /// Takes a page. It returns true where more of what changed is to be
  /// asked for.
  bool take(Json page, {RandomId? answers}) {
    for (final item in (page['items']! as List<Object?>).cast<Json>()) {
      final id = item['id'] as String? ?? 'line ${item['place']}';
      final change = item['change']! as int;
      final old = _items[id];
      if (old == null || (old['change']! as int) <= change) {
        // What was read on of a text that changed is of the old one.
        if (old != null && old['text'] != item['text']) {
          _rest.remove(id);
          _reading.remove(id);
        }
        _items[id] = item;
      }
    }
    for (final id in page['gone'] as List<Object?>? ?? const []) {
      _items.remove(id);
    }
    if (answers != null && answers.text == _askedOlder?.text) {
      _askedOlder = null;
      _reach(page);
      return false;
    }
    final change = page['change']! as int;
    if (answers != null && answers.text == _asked?.text) {
      _asked = null;
      // More of a latest page is what came before it.
      if (_behind && page['more']! as bool) {
        // The page's change is the last one it brought, of what is gone
        // too.
        held = change;
        return true;
      }
      // The latest page says whether anything is before it.
      if (!_behind) _reach(page);
      _behind = false;
      held = change;
    } else if (held != null && !_behind && change > held!) {
      held = change;
    }
    return false;
  }

  /// Takes how far back a latest or an older page reaches.
  void _reach(Json page) {
    final places = [
      for (final item in (page['items']! as List<Object?>).cast<Json>())
        item['place']! as int,
    ];
    final there = page['more']! as bool && places.isNotEmpty;
    _floor = there ? places.reduce((a, b) => a < b ? a : b) : null;
    older = there ? More.there : More.none;
  }

  /// The IDs of the owner's words the items are of.
  Set<String> get sent => {
    for (final item in _items.values)
      if (item['sentId'] case final String id) id,
  };

  /// The oldest first.
  List<ChatEntry> get entries {
    final floor = _floor;
    final items =
        _items.entries
            .where(
              (one) => floor == null || (one.value['place']! as int) >= floor,
            )
            .toList()
          ..sort(
            (a, b) =>
                (a.value['place']! as int).compareTo(b.value['place']! as int),
          );
    return [
      for (final MapEntry(key: id, value: item) in items) ...[
        _entry(id, item),
        if (item['work'] case final Json work) ?_line(work),
        if (item['sendWaits'] == true) SendLine('send $id'),
      ],
    ];
  }

  /// Whether the work [id] of one of the items has not ended.
  bool inHand(String id) => _items.values.any(
    (item) => switch (item['work']) {
      final Json work => work['id'] == id && _state(work).inHand,
      _ => false,
    },
  );

  static WorkState _state(Json work) =>
      WorkState.values.asNameMap()[work['state']] ?? WorkState.unknown;

  /// Null for one that ended well without a step, of which there is
  /// nothing to tell.
  static WorkLine? _line(Json work) {
    final state = _state(work);
    final steps = work['steps'] as int? ?? 0;
    if (steps == 0 && (state == WorkState.done || state == WorkState.unknown)) {
      return null;
    }
    DateTime? at(Object? time) => time is int && time > 0
        ? DateTime.fromMillisecondsSinceEpoch(time)
        : null;
    return WorkLine(
      'work ${work['id']}',
      work: work['id']! as String,
      state: state,
      steps: steps,
      startedAt: at(work['startedAt']),
      endedAt: at(work['endedAt']),
    );
  }

  ChatEntry _entry(String id, Json item) {
    if (item['line'] != null) return StaysOnHost(id);
    // A text that was cut shows that it goes on.
    final rest = from(id) == null ? More.none : _reading[id] ?? More.there;
    final text =
        '${item['text']}${_rest[id] ?? ''}${rest == More.none ? '' : '…'}';
    if (item['from'] == 'owner') {
      return OwnerWords(
        id,
        text,
        rest: rest,
        delivery: item['state'] == 'taken_back'
            ? Delivery.takenBack
            : Delivery.received,
      );
    }
    return BotReply(
      id,
      text,
      rest: rest,
      at: DateTime.fromMillisecondsSinceEpoch(item['at']! as int),
    );
  }
}
