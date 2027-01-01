import '../auth/session_port.dart';

/// An organization that only this person owns.
typedef OwnedOrganization = ({String slug, String name});

/// What deleting the account would do, and whether it was asked for.
class AccountDeletion {
  const AccountDeletion({
    required this.nickname,
    this.offered = false,
    this.dueAt,
    this.handOver = const [],
    this.connections = 0,
    this.appleByHand = false,
  });

  final String nickname;

  /// Whether this deployment takes a request. A server that does not say
  /// takes none here.
  final bool offered;

  /// When the account is erased; null where nothing was asked for.
  final DateTime? dueAt;

  /// What has to be handed over or deleted first.
  final List<OwnedOrganization> handOver;

  /// How many connected services asking cuts off.
  final int connections;

  /// The person has to remove garam in their Apple settings themselves.
  final bool appleByHand;
}

/// Why garam did not do what was asked of a deletion.
enum DeletionRefusal {
  /// The person signed in too long ago to ask.
  signInAgain,

  /// A request was sent and nothing that can be trusted came back: it may
  /// stand.
  unanswered,

  /// The person is the one owner of an organization.
  lastOwner,

  /// Erasing has begun.
  erasing,

  /// This deployment takes no request.
  off,

  /// garam says it cannot tell or take one for now.
  unavailable,

  /// Nothing was asked: garam was not reached, or did not say.
  unreachable,
}

class DeletionRefused implements Exception {
  const DeletionRefused(this.why, {this.organizations = const []});
  final DeletionRefusal why;

  /// What stands in the way, where [why] is [DeletionRefusal.lastOwner].
  final List<OwnedOrganization> organizations;

  @override
  String toString() => 'deletion refused: ${why.name}';
}

/// The page of an organization where it is dealt with, on the web.
enum OrganizationPage {
  members(['members']),
  settings(['settings']),
  companyData(['settings', 'data']);

  const OrganizationPage(this.path);

  /// Where it is, below the organization's own address.
  final List<String> path;
}

/// Deleting the account of the person signed in (ADR-0461 of
/// garam-server).
abstract interface class DeletionPort implements SessionPort {
  /// Whether a request went out that nothing has answered since, so the
  /// account may be being deleted.
  bool get deletionUnsure;

  /// Throws [DeletionRefused].
  Future<AccountDeletion> deletion();

  /// Whether the person is in an organization, and yes where unread: what
  /// it would cost a member is then said.
  Future<bool> inOrganization();

  /// Signs the same person in once more. Throws [SignInRefused], with
  /// [SignInRefusal.otherAccount] where it is somebody else.
  Future<void> signInAgain(String username, String password);

  /// The same with a provider. False where the person gave up there.
  Future<bool> signInAgainWith(SignInWith way);

  /// Asks for the deletion. Once garam says it stands, this phone forgets
  /// the session. Throws [DeletionRefused] and keeps everything.
  Future<void> requestDeletion();

  /// Takes the request back. Throws [DeletionRefused].
  Future<void> keepAccount();

  Future<void> openOrganization(String slug, OrganizationPage page);
}
