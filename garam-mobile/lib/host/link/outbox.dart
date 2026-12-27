/// The owner's words that are not yet among a chat's items, and how far
/// each got (ADR-0447 §5). The exchange keeps the words that wait; this
/// holds what the screen says of them, from them and from the receipts.
library;

import 'package:garam_remote/garam_remote.dart' show Hash, Json, RandomId;

import '../chat.dart';
import 'peer_state.dart';

class Outbox {
  /// By the word's ID, in the order they were written.
  final _words = <String, _Words>{};

  /// The words a `chat.take_back` of this run names, by its own ID.
  final _takings = <String, String>{};

  void wrote(
    Hash host,
    RandomId id, {
    required String chat,
    required String text,
  }) => _words[id.text] = _Words(host, chat, text);

  void taking(RandomId takeBack, String id) => _takings[takeBack.text] = id;

  /// Takes what waits for [host]: the words of an earlier run among them,
  /// and which of them garam may have. It returns whether anything changed.
  bool waiting(Hash host, List<Waiting> waiting) {
    var changed = false;
    for (final one in waiting) {
      if (one.name != 'chat.write') continue;
      final chat = one.data?['chat'] as String?;
      if (chat == null) continue;
      var words = _words[one.id.text];
      if (words == null) {
        words = _words[one.id.text] = _Words(
          host,
          chat,
          one.data!['text']! as String,
        );
        changed = true;
      }
      if (words.tried != one.tried) changed = true;
      words.tried = one.tried;
    }
    return changed;
  }

  void receipt(Hash host, RandomId answers, Json data) {
    final outcome = data['outcome'];
    if (_takings.remove(answers.text) case final taken?) {
      // Refused, it was too late, and its own receipt says what became.
      if (outcome == 'taken_back') _of(host, taken)?.end = Delivery.takenBack;
      return;
    }
    _of(host, answers.text)?.end = switch (outcome) {
      'received' => Delivery.received,
      'taken_back' => Delivery.takenBack,
      _ => Delivery.notDelivered,
    };
  }

  /// The word's time ran out.
  void ended(Hash host, Waiting word) =>
      _of(host, word.id.text)?.end = Delivery.notDelivered;

  _Words? _of(Hash host, String id) {
    final words = _words[id];
    return words?.host == host ? words : null;
  }

  /// The text of the words [id] of the chat, null where none are held.
  String? text(Hash host, String chat, String id) {
    final words = _of(host, id);
    return words?.chat == chat ? words!.text : null;
  }

  void forget(String id) => _words.remove(id);

  void forgetAllBut(Set<Hash> hosts) =>
      _words.removeWhere((_, words) => !hosts.contains(words.host));

  void clear() {
    _words.clear();
    _takings.clear();
  }

  /// What the chat shows after its items. [items] are the IDs of the words
  /// those already show.
  List<OwnerWords> of(
    Hash host,
    String chat, {
    required bool pcOn,
    required Set<String> items,
  }) {
    _words.removeWhere((id, _) => items.contains(id));
    return [
      for (final MapEntry(key: id, value: words) in _words.entries)
        if (words.host == host && words.chat == chat)
          OwnerWords(
            id,
            words.text,
            delivery:
                words.end ??
                (!pcOn && words.tried ? Delivery.held : Delivery.sending),
          ),
    ];
  }
}

class _Words {
  _Words(this.host, this.chat, this.text);

  final Hash host;

  /// Its ID at the PC.
  final String chat;
  final String text;
  var tried = false;

  /// Set once it is known what became of them.
  Delivery? end;
}
