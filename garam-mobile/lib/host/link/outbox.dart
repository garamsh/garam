/// The owner's words that are not yet among a chat's items and the answers
/// with no receipt, and how far each got (ADR-0447 §5). The exchange keeps
/// the words that wait; this holds what the screens say of them, from them
/// and from the receipts.
library;

import 'package:garam_remote/garam_remote.dart' show Hash, Json, RandomId;

import '../chat.dart';
import '../home.dart';
import 'peer_state.dart';

class Outbox {
  /// By the word's ID, in the order they were written.
  final _words = <String, _Words>{};

  /// By the answer's ID.
  final _answers = <String, _Answer>{};

  /// The words a `chat.take_back` of this run names, by its own ID.
  final _takings = <String, String>{};

  void wrote(
    Hash host,
    RandomId id, {
    required String chat,
    required String text,
  }) => _words[id.text] = _Words(host, chat, text);

  void answered(
    Hash host,
    RandomId id, {
    required String card,
    required String pick,
  }) => _answers[id.text] = _Answer(host, card, pick);

  /// The ID of the answer to [card] that has no receipt, if any.
  String? answerTo(Hash host, String card) => _answers.entries
      .where((one) => one.value.host == host && one.value.card == card)
      .firstOrNull
      ?.key;

  /// The answers to cards of [host], by the card. One is waiting where its
  /// PC is off and garam may have it, and can then be taken back.
  Map<String, PendingAnswer> pending(Hash host, {required bool pcOn}) => {
    for (final one in _answers.values)
      if (one.host == host)
        one.card: PendingAnswer(one.pick, waiting: !pcOn && one.tried),
  };

  void taking(RandomId takeBack, String id) => _takings[takeBack.text] = id;

  /// Takes what waits for [host]: the words of an earlier run among them,
  /// and which of them garam may have. It returns whether anything changed.
  bool waiting(Hash host, List<Waiting> waiting) {
    var changed = false;
    for (final one in waiting) {
      if (one.name == 'card.answer') {
        if (_waitingAnswer(host, one)) changed = true;
        continue;
      }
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

  bool _waitingAnswer(Hash host, Waiting one) {
    var changed = false;
    var answer = _answers[one.id.text];
    if (answer == null) {
      final card = one.data!['card']! as String;
      final pick = one.data!['pick'] as String?;
      if (pick == null) return false;
      answer = _answers[one.id.text] = _Answer(host, card, pick);
      changed = true;
    }
    if (answer.tried != one.tried) changed = true;
    answer.tried = one.tried;
    return changed;
  }

  void receipt(Hash host, RandomId answers, Json data) {
    final outcome = data['outcome'];
    if (_takings.remove(answers.text) case final taken?) {
      // Refused, it was too late, and its own receipt says what became.
      if (outcome == 'taken_back') {
        _of(host, taken)?.end = Delivery.takenBack;
        _drop(host, taken);
      }
      return;
    }
    // The card as it stands says what became of an answer.
    _drop(host, answers.text);
    _of(host, answers.text)?.end = switch (outcome) {
      'received' => Delivery.received,
      'taken_back' => Delivery.takenBack,
      _ => Delivery.notDelivered,
    };
  }

  /// The word's time ran out.
  void ended(Hash host, Waiting word) {
    _of(host, word.id.text)?.end = Delivery.notDelivered;
    _drop(host, word.id.text);
  }

  void _drop(Hash host, String answer) {
    if (_answers[answer]?.host == host) _answers.remove(answer);
  }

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

  void forgetAllBut(Set<Hash> hosts) {
    _words.removeWhere((_, words) => !hosts.contains(words.host));
    _answers.removeWhere((_, answer) => !hosts.contains(answer.host));
  }

  void clear() {
    _words.clear();
    _answers.clear();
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

class _Answer {
  _Answer(this.host, this.card, this.pick);

  final Hash host;

  /// Its ID at the PC.
  final String card;
  final String pick;
  var tried = false;
}
