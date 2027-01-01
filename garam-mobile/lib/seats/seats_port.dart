/// The places organizations keep for members' bots (ADR-0394), as far as
/// a phone answers them: it declines and it approves. Accepting is done
/// where the bot runs.
library;

/// What a seat waits for the person to answer.
enum SeatStand {
  /// A member applied and the person keeps the seats.
  application,

  /// The organization asks for the person's bot.
  request,

  /// The seat of the person's bot has later terms.
  changed,
}

/// The names a seat is read and drawn by.
class SeatWait {
  const SeatWait({
    required this.seat,
    required this.org,
    required this.orgName,
    required this.stand,
    required this.name,
    required this.at,
    this.member = '',
  });

  /// The seat's address.
  final String seat;

  /// The organization's slug and name.
  final String org, orgName;
  final SeatStand stand;

  /// The seat's name.
  final String name;
  final DateTime at;

  /// Who applied, of an [SeatStand.application].
  final String member;
}

/// What was read of the seats that wait.
class SeatWaits {
  const SeatWaits(this.list, {this.unread = const {}});

  final List<SeatWait> list;

  /// The slugs and names of the organizations whose seats were not
  /// read, so that what waited there before is kept.
  final Map<String, String> unread;
}

/// A seat as it is read to be answered.
class SeatTerms {
  const SeatTerms({
    required this.wait,
    required this.job,
    required this.version,
    this.instructions,
    this.accepted,
    this.request = '',
  });

  final SeatWait wait;
  final String job;

  /// Absent where the person may not read them.
  final String? instructions;

  /// What the bot runs with now, of changed terms.
  final String? accepted;

  /// The version an answer names.
  final int version;

  /// The request or application an answer names; empty of changed
  /// terms.
  final String request;
}

enum SeatRightKind { team, project, role, page, appConnection, policy }

/// One thing the next bot of a seat may be given.
class SeatRight {
  const SeatRight({
    required this.id,
    required this.kind,
    this.name,
    this.role,
    this.givable = false,
  });

  final String id;

  /// Absent for a kind this build does not know.
  final SeatRightKind? kind;

  /// Absent where the person may not read what it is.
  final String? name;
  final String? role;

  /// Whether it can be given. A policy is written by hand, so never.
  final bool givable;
}

/// The seat or its rights could not be read.
class SeatsUnread implements Exception {
  const SeatsUnread();
}

/// An answer was not taken, or nobody can tell whether it was.
class SeatRefused implements Exception {
  const SeatRefused({this.changed = false});

  /// Whether the seat changed since it was read.
  final bool changed;
}

abstract interface class SeatsPort {
  /// What waits for the person, in their own seats and in the
  /// organizations [orgs] names by slug. Throws [SeatsUnread] where
  /// their own cannot be read.
  Future<SeatWaits> waiting(Map<String, String> orgs);

  /// The seat of [wait] as it is now; null where it no longer waits
  /// for this answer.
  Future<SeatTerms?> read(SeatWait wait);

  /// What an application's approval may give; null for an older app's
  /// application, which is given nothing here.
  Future<List<SeatRight>?> rights(SeatTerms terms);

  /// Approves an application with [rights], the ids that were shown and
  /// left on; null as [rights] answered it. Throws [SeatRefused], as
  /// [decline] does.
  Future<void> approve(SeatTerms terms, List<String>? rights);

  Future<void> decline(SeatTerms terms);
}
