/// The shapes of the words' data, as words.schema.json has them, which a
/// test holds. A member that is not known is passed over. The limits the
/// schema sets on a text or a number are for the caller to hold.
library;

import 'codec.dart';
import 'refusal.dart';

sealed class Shape {
  const Shape();

  /// Whether [value] has the shape. Null never does.
  bool fits(Object? value);
}

/// A value without members.
final class Leaf extends Shape {
  const Leaf(this.type, this._fits);

  /// By the names of JSON Schema.
  final String type;
  final bool Function(Object? value) _fits;

  @override
  bool fits(Object? value) => _fits(value);
}

final class ListOf extends Shape {
  const ListOf(this.of);

  final Shape of;

  @override
  bool fits(Object? value) => value is List<Object?> && value.every(of.fits);
}

final class ObjectOf extends Shape {
  const ObjectOf(this.required, {this.optional = const {}, this.rule});

  final Map<String, Shape> required, optional;

  /// What the members have to be together.
  final bool Function(Json members)? rule;

  @override
  bool fits(Object? value) =>
      value is Json &&
      required.entries.every((one) => one.value.fits(value[one.key])) &&
      optional.entries.every(
        (one) => !value.containsKey(one.key) || one.value.fits(value[one.key]),
      ) &&
      (rule?.call(value) ?? true);
}

bool _reads(void Function() read) {
  try {
    read();
    return true;
  } on Refusal {
    return false;
  }
}

bool _isText(Object? value) => value is String;
bool _isInteger(Object? value) => value is int;
bool _isFlag(Object? value) => value is bool;
bool _isBytes(Object? value) => _reads(() => fromBase64(value));
bool _isHash(Object? value) => _reads(() => Hash.read(value));
bool _isRandomId(Object? value) => _reads(() => RandomId.read(value));

const textShape = Leaf('string', _isText);
const integerShape = Leaf('integer', _isInteger);
const _flag = Leaf('boolean', _isFlag);
const _bytes = Leaf('string', _isBytes);
const _hash = Leaf('string', _isHash);
const randomIdShape = Leaf('string', _isRandomId);

const _signed = ObjectOf({'document': _bytes, 'signature': _bytes});

/// The owner's own space or an organization's.
const _space = ObjectOf(
  {'kind': textShape},
  optional: {'name': textShape},
  rule: _isNamedByKind,
);

const _itemRef = ObjectOf({'kind': textShape, 'id': textShape});

const _bot = ObjectOf(
  {'id': textShape, 'name': textShape, 'state': textShape},
  optional: {'look': textShape, 'space': _space},
);

const _chat = ObjectOf(
  {
    'id': textShape,
    'title': textShape,
    'change': integerShape,
    'unread': integerShape,
  },
  optional: {
    'bots': ListOf(textShape),
    'archived': _flag,
    'last': ObjectOf({'text': textShape, 'at': integerShape}),
  },
);

const _fact = ObjectOf(
  {'name': textShape, 'value': textShape},
  optional: {'of': textShape},
);

const _entry = ObjectOf(
  {
    'id': textShape,
    'kind': textShape,
    'bot': textShape,
    'text': textShape,
    'at': integerShape,
    'state': textShape,
    'here': _flag,
  },
  optional: {
    'chat': textShape,
    'space': _space,
    'sender': ObjectOf({'name': textShape}),
    'title': textShape,
    'textBytes': integerShape,
    'buttons': ListOf(
      ObjectOf(
        {'const': textShape},
        optional: {'title': textShape, 'note': textShape},
      ),
    ),
    'facts': ListOf(_fact),
    'digest': textShape,
    'answer': ObjectOf(
      {'action': textShape, 'at': integerShape},
      optional: {'pick': textShape, 'words': textShape, 'device': textShape},
    ),
  },
);

const _work = ObjectOf(
  {'id': textShape, 'bot': textShape, 'state': textShape},
  optional: {
    'chat': textShape,
    'name': textShape,
    'done': integerShape,
    'total': integerShape,
    'startedAt': integerShape,
    'endedAt': integerShape,
    'steps': integerShape,
  },
);

/// A message of a chat, or the line in the place of some, which has
/// place, change and line alone.
const _item = ObjectOf(
  {'place': integerShape, 'change': integerShape},
  optional: {
    'line': textShape,
    'id': textShape,
    'from': textShape,
    'device': textShape,
    'sentId': randomIdShape,
    'at': integerShape,
    'text': textShape,
    'textBytes': integerShape,
    'repliesTo': textShape,
    'quoted': ObjectOf({'from': textShape, 'text': textShape}),
    'files': integerShape,
    'work': _work,
    'card': _entry,
    'state': textShape,
  },
  rule: _isMessageOrLine,
);

const _step = ObjectOf(
  {'id': textShape, 'state': textShape, 'startedAt': integerShape},
  optional: {
    'parent': textShape,
    'name': textShape,
    'tool': textShape,
    'kind': textShape,
    'title': textShape,
    'command': textShape,
    'output': textShape,
    'outputBytes': integerShape,
    'exitCode': integerShape,
    'endedAt': integerShape,
  },
);

const _view = ObjectOf({}, optional: {'after': integerShape});
const _workOnly = ObjectOf({'work': textShape});

/// By the word's name, for each word that has data.
const dataShapes = <String, ObjectOf>{
  'chat.write': ObjectOf(
    {'text': textShape, 'writtenAt': integerShape},
    optional: {'bot': textShape, 'chat': textShape, 'repliesTo': textShape},
    rule: _hasBotOrChat,
  ),
  'chat.take_back': ObjectOf({'sent': randomIdShape}),
  'card.answer': ObjectOf(
    {'card': textShape, 'digest': textShape, 'action': textShape},
    optional: {'pick': textShape, 'words': textShape},
    rule: _accepts,
  ),
  'erased': ObjectOf({'number': integerShape}),
  'view.get': _view,
  'view.open': _view,
  'chat.get': ObjectOf(
    {'chat': textShape},
    optional: {
      'after': integerShape,
      'before': integerShape,
      'limit': integerShape,
    },
    rule: _hasOneDirection,
  ),
  'chat.open': ObjectOf({'chat': textShape}, optional: {'after': integerShape}),
  'chat.read': ObjectOf({'chat': textShape, 'place': integerShape}),
  'message.get': ObjectOf({
    'chat': textShape,
    'message': textShape,
    'from': integerShape,
  }),
  'steps.get': ObjectOf({'work': textShape}, optional: {'after': integerShape}),
  'work.stop': _workOnly,
  'send.open': ObjectOf({'card': textShape}),
  'send.answer': ObjectOf({
    'card': textShape,
    'digest': textShape,
    'button': textShape,
    'value': _hash,
    'approval': ObjectOf(
      {'signature': _bytes},
      optional: {'authenticatorData': _bytes, 'clientDataJSON': _bytes},
      rule: _hasBothOrNone,
    ),
  }),
  'receipt': ObjectOf(
    {'outcome': textShape},
    optional: {
      'reason': textShape,
      'entry': _entry,
      'chat': textShape,
      'message': textShape,
    },
    rule: _hasReason,
  ),
  'news': ObjectOf(
    {'about': textShape, 'at': integerShape},
    optional: {
      'device': _hash,
      'bot': textShape,
      'name': textShape,
      'chat': textShape,
      'message': textShape,
      'entry': _entry,
      'text': textShape,
    },
  ),
  'list.confirmed': ObjectOf({'entry': _hash}),
  'view': ObjectOf(
    {
      'number': integerShape,
      'whole': _flag,
      'page': integerShape,
      'pages': integerShape,
      'at': integerShape,
    },
    optional: {
      'bots': ListOf(_bot),
      'chats': ListOf(_chat),
      'entries': ListOf(_entry),
      'entriesTotal': integerShape,
      'works': ListOf(_work),
      'worksTotal': integerShape,
      'have': ListOf(_itemRef),
      'gone': ListOf(_itemRef),
    },
  ),
  'chat.page': ObjectOf(
    {
      'chat': textShape,
      'change': integerShape,
      'items': ListOf(_item),
      'more': _flag,
    },
    optional: {'gone': ListOf(textShape), 'works': ListOf(_work)},
  ),
  'message.part': ObjectOf({
    'chat': textShape,
    'message': textShape,
    'from': integerShape,
    'text': textShape,
    'textBytes': integerShape,
  }),
  'steps': ObjectOf({
    'work': textShape,
    'number': integerShape,
    'steps': ListOf(_step),
    'more': _flag,
  }),
  'work.stopped': _workOnly,
  'send.value': ObjectOf(
    {
      'card': textShape,
      'digest': textShape,
      'value': _hash,
      'recipient': textShape,
      'text': textShape,
      'buttons': ListOf(textShape),
    },
    optional: {'recipientSpace': _space, 'facts': ListOf(_fact)},
  ),
  'send.result': ObjectOf({'entry': _entry}),
  'refused': ObjectOf({'reason': textShape}),
  'erase': ObjectOf(
    {'items': ListOf(_itemRef)},
    optional: {
      'all': _flag,
      'keys': _flag,
      'undelivered': ListOf(randomIdShape),
    },
  ),
  'letter': ObjectOf({
    'bot': textShape,
    'name': textShape,
    'to': textShape,
    'text': textShape,
    'outside': _flag,
  }),
  'names': ObjectOf({
    'revision': integerShape,
    'bots': ListOf(
      ObjectOf({'id': textShape, 'name': textShape, 'line': textShape}),
    ),
  }),
  'resend': ObjectOf(
    {},
    optional: {
      'numbers': ListOf(integerShape),
      'oldKey': integerShape,
      'keyDocument': _signed,
    },
    rule: _asksForSomething,
  ),
};

/// An empty text says no more than a missing one.
bool _says(Json members, String name) => (members[name] ?? '') != '';

/// An organization has a name and the owner's own space none. One of a kind
/// that is not known may have either.
bool _isNamedByKind(Json members) => switch (members['kind']) {
  'organization' => _says(members, 'name'),
  'personal' => !_says(members, 'name'),
  _ => true,
};

bool _hasBotOrChat(Json members) =>
    _says(members, 'bot') != _says(members, 'chat');

bool _accepts(Json members) => members['action'] == 'accept'
    ? _says(members, 'pick') != _says(members, 'words')
    : !_says(members, 'pick') && !_says(members, 'words');

bool _hasOneDirection(Json members) =>
    !members.containsKey('after') || !members.containsKey('before');

bool _hasBothOrNone(Json members) =>
    members.containsKey('authenticatorData') ==
    members.containsKey('clientDataJSON');

bool _hasReason(Json members) =>
    members['outcome'] != 'refused' || _says(members, 'reason');

bool _isMessageOrLine(Json members) {
  final message =
      _says(members, 'id') &&
      _says(members, 'from') &&
      (members['at'] ?? 0) != 0 &&
      members.containsKey('text');
  return message != (members['line'] == 'stays_on_host');
}

bool _asksForSomething(Json members) =>
    members.containsKey('numbers') ||
    (members['oldKey'] ?? 0) != 0 && members.containsKey('keyDocument');
