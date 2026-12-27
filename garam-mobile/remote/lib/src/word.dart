import 'dart:convert';
import 'dart:typed_data';

import 'codec.dart';
import 'device.dart';
import 'refusal.dart';
import 'shapes.dart';

/// How garam and the recipient treat an envelope. Each class has its own
/// numbers for each sender and recipient.
enum EnvelopeClass {
  /// It arrives once, and one that is missing is asked for.
  kept(Duration(days: 7)),

  /// It is worth something now, and is dropped when it is late.
  live(Duration(minutes: 2)),

  /// A state of which only the newest counts.
  latest(Duration(days: 30));

  const EnvelopeClass(this.lasts);

  /// How long one is worth something.
  final Duration lasts;
}

/// The most bytes of a word.
const maxWord = 64 * 1024 - 4;

/// Whether a word names one that it answers.
enum _Answers { never, may, must }

typedef _Way = bool Function(Device from, Device to);

bool _toHost(Device from, Device to) => from.role.views && to.role.hosts;
bool _toViewer(Device from, Device to) => _toHost(to, from);
bool _between(Device from, Device to) =>
    from.kind == Kind.pc &&
    to.kind == Kind.pc &&
    from.role.hosts &&
    to.role.hosts;
bool _either(Device from, Device to) =>
    _toHost(from, to) || _toViewer(from, to) || _between(from, to);
bool _byBrowser(Device from, Device to) =>
    from.kind == Kind.browser && _toHost(from, to);
bool _fromHost(Device from, Device to) =>
    _toViewer(from, to) || _between(from, to);

const _kept = EnvelopeClass.kept;
const _live = EnvelopeClass.live;
const _latest = EnvelopeClass.latest;

/// The words, a closed table. One that has data has a shape for it.
const _words = <String, (EnvelopeClass, _Way, _Answers)>{
  'chat.write': (_kept, _toHost, _Answers.never),
  'chat.take_back': (_kept, _toHost, _Answers.never),
  'card.answer': (_kept, _toHost, _Answers.never),
  'erased': (_kept, _toHost, _Answers.never),
  'view.get': (_live, _toHost, _Answers.never),
  'view.open': (_live, _toHost, _Answers.never),
  'chat.get': (_live, _toHost, _Answers.never),
  'chat.open': (_live, _toHost, _Answers.never),
  'chat.read': (_live, _toHost, _Answers.never),
  'message.get': (_live, _toHost, _Answers.never),
  'steps.get': (_live, _toHost, _Answers.never),
  'work.stop': (_live, _toHost, _Answers.never),
  'send.open': (_live, _toHost, _Answers.never),
  'send.answer': (_live, _toHost, _Answers.never),
  'opened': (_latest, _byBrowser, _Answers.never),
  'receipt': (_kept, _fromHost, _Answers.must),
  'news': (_kept, _toViewer, _Answers.never),
  'list.confirmed': (_kept, _fromHost, _Answers.never),
  'taken_back': (_kept, _fromHost, _Answers.never),
  'view': (_live, _toViewer, _Answers.may),
  'chat.page': (_live, _toViewer, _Answers.may),
  'message.part': (_live, _toViewer, _Answers.must),
  'steps': (_live, _toViewer, _Answers.may),
  'work.stopped': (_live, _toViewer, _Answers.must),
  'send.value': (_live, _toViewer, _Answers.must),
  'send.result': (_live, _toViewer, _Answers.must),
  'refused': (_live, _toViewer, _Answers.must),
  'erase': (_latest, _toViewer, _Answers.never),
  'letter': (_kept, _between, _Answers.never),
  'names': (_kept, _between, _Answers.never),
  'resend': (_live, _either, _Answers.never),
  'ack': (_live, _either, _Answers.never),
};

/// What an opened envelope says.
final class Word {
  /// Writes a word. [received] is up to which all of the other device's
  /// kept numbers came, and [oldest] the lowest one this device still
  /// keeps, or the next it will give.
  Word(
    this.name, {
    this.answers,
    this.data,
    this.received = 0,
    this.oldest = 1,
    RandomId? id,
  }) : id = id ?? RandomId.random();

  final String name;
  final RandomId id;

  /// The ID of the word this one answers.
  final RandomId? answers;
  final int received, oldest;

  /// Its members have the shape of the word's name in words.schema.json,
  /// null for a word that has none.
  final Json? data;

  /// The word as it is sealed. Its data is held to its shape, and a text
  /// with half a character, which no reader takes, is refused.
  Uint8List get bytes {
    final written = utf8.encode(
      jsonEncode({
        'word': name,
        'id': id.text,
        'answers': ?answers?.text,
        'received': received,
        'oldest': oldest,
        'data': ?data,
      }),
    );
    if (written.length > maxWord) throw Refusal.size;
    if (readWord(written).refused case final refused?) throw refused;
    _checkShape();
    return written;
  }

  /// Refuses a word that [from] may not say to [to] in an envelope of
  /// [envelopeClass], or that has not the shape its name asks for.
  void checkSaidBy(Device from, Device to, EnvelopeClass envelopeClass) {
    final (saidIn, way, _) = _words[name]!;
    if (saidIn != envelopeClass || !way(from, to)) throw Refusal.word;
    _checkShape();
  }

  void _checkShape() {
    final (_, _, asks) = _words[name]!;
    final shape = dataShapes[name];
    if (asks == _Answers.must && answers == null ||
        asks == _Answers.never && answers != null ||
        (shape == null ? data != null : !shape.fits(data))) {
      throw Refusal.word;
    }
  }
}

/// What a word's bytes say. [id] is there beside a refusal too, where it
/// could be read, and [received] and [oldest] beside one of the word's
/// name or data.
typedef ReadWord = ({
  Word? word,
  RandomId? id,
  int received,
  int oldest,
  Refusal? refused,
});

/// Reads a word as Section 10.1 says: a member that is not known is passed
/// over, and one that is repeated at any depth, or written in other
/// capitals, does not count as the one it looks like.
ReadWord readWord(Uint8List bytes) {
  ReadWord refuse(
    Refusal why, {
    RandomId? id,
    int received = 0,
    int oldest = 0,
  }) => (word: null, id: id, received: received, oldest: oldest, refused: why);

  final Object? members;
  try {
    members = readStrictly(bytes);
  } on FormatException {
    return refuse(Refusal.word);
  }
  if (members is! Json || !randomIdShape.fits(members['id'])) {
    return refuse(Refusal.word);
  }
  final id = RandomId.read(members['id']);
  final data = members['data'];
  if (!_wordShape.fits(members) ||
      members.containsKey('data') && data == null) {
    return refuse(Refusal.word, id: id);
  }
  final name = members['word']! as String;
  final received = members['received']! as int;
  final oldest = members['oldest']! as int;
  if (received < 0 ||
      received > maxInteger ||
      oldest < 1 ||
      oldest > maxInteger) {
    return refuse(Refusal.word, id: id);
  }
  if (!_words.containsKey(name) || data is! Json?) {
    final why = _words.containsKey(name) ? Refusal.word : Refusal.unknownWord;
    return refuse(why, id: id, received: received, oldest: oldest);
  }
  return (
    word: Word(
      name,
      id: id,
      answers: switch (members['answers']) {
        null => null,
        final answers => RandomId.read(answers),
      },
      received: received,
      oldest: oldest,
      data: data,
    ),
    id: id,
    received: received,
    oldest: oldest,
    refused: null,
  );
}

/// The members beside the data.
const _wordShape = ObjectOf(
  {
    'word': textShape,
    'id': randomIdShape,
    'received': integerShape,
    'oldest': integerShape,
  },
  optional: {'answers': randomIdShape},
);
