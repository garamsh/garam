/// What a list of every organization does not hold, and why.
class Gaps {
  const Gaps({
    this.absent = false,
    this.notYet = const [],
    this.slow = const [],
  });

  /// The server does not have the list at all.
  final bool absent;

  /// The names of the organizations that do not have it yet.
  final List<String> notYet;

  /// The names of the organizations that did not answer in time.
  final List<String> slow;

  bool get none => !absent && notYet.isEmpty && slow.isEmpty;
}
