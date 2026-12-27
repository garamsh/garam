/// Whose a space is, as a word's data has it for a bot, an entry or the
/// recipient of a send.
sealed class Space {
  const Space();

  /// Reads the member of a word that was opened, null where it is missing.
  factory Space.of(Object? member) => switch (member) {
    {'kind': 'personal'} => const PersonalSpace(),
    {'kind': 'organization', 'name': final String name} => OrganizationSpace(
      name,
    ),
    _ => const UnknownSpace(),
  };
}

/// The owner's own, which the app names in words of its own.
final class PersonalSpace extends Space {
  const PersonalSpace();
}

final class OrganizationSpace extends Space {
  const OrganizationSpace(this.name);

  /// Anyone can name an organization as they like, also as the app names
  /// the owner's own space.
  final String name;
}

/// The host does not know it, or it is of a kind that is not known here. It
/// is never shown as the owner's own. A name that came with it is not kept.
final class UnknownSpace extends Space {
  const UnknownSpace();
}
