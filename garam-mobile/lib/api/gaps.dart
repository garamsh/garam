/// What a list of every organization does not hold, and why.
class Gaps {
  const Gaps({
    this.absent = false,
    this.notYet = const [],
    this.slow = const [],
    this.moving = const [],
    this.allMoving = false,
  });

  /// The server does not have the list at all.
  final bool absent;

  /// The names of the organizations that do not have it yet.
  final List<String> notYet;

  /// The names of the organizations that did not answer in time.
  final List<String> slow;

  /// The names of the organizations whose tasks are being moved.
  final List<String> moving;

  /// Whether nothing could be read because what there was to read is
  /// being moved.
  final bool allMoving;

  bool get none =>
      !absent && !allMoving && notYet.isEmpty && slow.isEmpty && moving.isEmpty;
}
