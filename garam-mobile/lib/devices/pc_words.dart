/// The particle Korean puts after [name] before 연결: 과 after a Hangul
/// syllable that ends in a consonant, and 와 after any other, which is
/// what follows the letters "PC".
String withParticle(String name) {
  if (name.isEmpty) return '와';
  final last = name.codeUnitAt(name.length - 1);
  final closed = last >= 0xAC00 && last <= 0xD7A3 && (last - 0xAC00) % 28 != 0;
  return closed ? '과' : '와';
}
