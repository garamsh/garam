/// A question a bot put to the person in their chat (ADR-0432). Its
/// words are the bot's: material to read, drawn as plain words.
library;

/// What a card asks. Only a [choose] is answered on a phone.
enum CardKind {
  choose,
  contact,
  skill,
  connector,
  send,
  automation,
  call,

  /// A kind this build does not know.
  unknown,
}

enum CardState {
  open,
  answered,
  withdrawn,

  /// A state this build does not know.
  unknown,
}

class CardChoice {
  const CardChoice(this.value, this.title, {this.note});

  /// What an answer names the choice by.
  final String value;
  final String title;
  final String? note;
}

/// A service whose content the bot read, and which asks to be named
/// wherever that content is shown. [url] is null where the service's
/// address is not one to lead to.
class CardSource {
  const CardSource(this.name, {this.url});

  final String name;
  final Uri? url;
}

class CardAnswered {
  const CardAnswered({required this.at, this.said, this.declined = false});

  /// The words written or the choice taken; null where the card was
  /// turned down or closed.
  final String? said;
  final bool declined;
  final DateTime at;
}

class ChatCard {
  const ChatCard({
    required this.id,
    required this.kind,
    required this.message,
    required this.revision,
    required this.state,
    required this.at,
    this.choices = const [],
    this.task,
    this.answered,
    this.from = const [],
  });

  final String id;
  final CardKind kind;
  final String message;
  final String revision;
  final CardState state;
  final DateTime at;
  final List<CardChoice> choices;

  /// The task whose question the card draws, which is answered there.
  final String? task;
  final CardAnswered? answered;
  final List<CardSource> from;
}

/// The card is not there for this person.
class CardGone implements Exception {
  const CardGone();
}

/// The card could not be read.
class CardUnread implements Exception {
  const CardUnread();
}

/// An answer was not kept, or nobody can tell whether it was. With
/// [changed], what the card asks is no longer what was read.
class CardUnanswered implements Exception {
  const CardUnanswered({this.unsure = false, this.changed = false});

  final bool unsure, changed;
}

/// Where the screens read and answer a bot's cards. [bot] is the bot's
/// GRN.
abstract interface class CardsPort {
  Future<ChatCard> read(String org, String bot, String card);

  /// Answers [card] with a choice's [CardChoice.value] or with the
  /// person's own words. Throws [CardUnanswered].
  Future<void> answer(String org, ChatCard card, String pick);

  /// As [answer], in the person's own words.
  Future<void> say(String org, ChatCard card, String words);
}
