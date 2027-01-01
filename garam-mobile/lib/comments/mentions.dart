/// A mention as a comment's Markdown writes it:
/// `[@name](person:<GRN>)`.
library;

final _mention = RegExp(r'\[@((?:\\.|[^\]\\])*)\]\(person:([^)\s]+)\)');

String _plain(String name) =>
    name.replaceAllMapped(RegExp(r'\\(.)'), (m) => m[1]!);

String _escaped(String name) =>
    name.replaceAllMapped(RegExp(r'[\\\[\]]'), (m) => '\\${m[0]}');

/// The names [body] calls, each by whom it names.
Map<String, String> mentionNames(String body) => {
  for (final match in _mention.allMatches(body)) match[2]!: _plain(match[1]!),
};

/// A mention picked while writing: the words `@name` stand for it.
typedef Picked = ({String ref, String name});

/// [body] with each mention written as `@name`, and who each one is, in
/// the order they stand.
(String, List<Picked>) unmention(String body) {
  final picked = <Picked>[];
  final words = body.replaceAllMapped(_mention, (match) {
    final name = _plain(match[1]!);
    picked.add((ref: match[2]!, name: name));
    return '@$name';
  });
  return (words, picked);
}

/// [words] with each `@name` that was picked written as a mention. Two
/// of one name are taken in the order they were picked, and the last of
/// them stands for any further one.
String mention(String words, List<Picked> picked) {
  if (picked.isEmpty) return words;
  final left = <String, List<String>>{};
  for (final one in picked) {
    (left[one.name] ??= []).add(one.ref);
  }
  // The longest first, so that a name inside another is not taken.
  final names = left.keys.toList()
    ..sort((a, b) => b.length.compareTo(a.length));
  final any = RegExp('@(${names.map(RegExp.escape).join('|')})');
  return words.replaceAllMapped(any, (match) {
    final refs = left[match[1]]!;
    final ref = refs.length > 1 ? refs.removeAt(0) : refs.first;
    return '[@${_escaped(match[1]!)}](person:$ref)';
  });
}
