/// The particle Korean puts after [name] before 연결: 과 after a Hangul
/// syllable that ends in a consonant, and 와 after any other, which is
/// what follows the letters "PC".
String withParticle(String name) => _closed(name) ? '과' : '와';

/// The particle that marks [name] as what is acted on.
String objectParticle(String name) => _closed(name) ? '을' : '를';

/// The particle that marks [name] as who acts.
String subjectParticle(String name) => _closed(name) ? '이' : '가';

/// The particle that marks [name] as what is done with. A final ㄹ takes
/// the short one.
String meansParticle(String name) =>
    _closed(name) && (name.codeUnitAt(name.length - 1) - 0xAC00) % 28 != 8
    ? '으로'
    : '로';

bool _closed(String name) {
  if (name.isEmpty) return false;
  final last = name.codeUnitAt(name.length - 1);
  return last >= 0xAC00 && last <= 0xD7A3 && (last - 0xAC00) % 28 != 0;
}
