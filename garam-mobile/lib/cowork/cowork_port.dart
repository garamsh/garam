/// The organization's Cowork, as garam keeps it and the person signed in
/// may read and change it. Nothing read here is kept on the phone.
library;

/// What a page is. A folder holds others and has no words of its own.
enum CoworkKind { page, folder, file, canvas, room }

/// The organization whose Cowork is read.
class CoworkOrg {
  const CoworkOrg({required this.slug, required this.name});

  /// What names it in an address.
  final String slug;
  final String name;
}

/// The file a page keeps.
class CoworkFile {
  const CoworkFile({
    required this.name,
    required this.mediaType,
    required this.bytes,
  });

  final String name, mediaType;
  final int bytes;
}

/// One page in a list.
class CoworkEntry {
  const CoworkEntry({
    required this.id,
    required this.title,
    required this.kind,
    required this.changedAt,
    this.parent,
    this.parentTitle,
    this.editor,
    this.file,
  });

  final String id;

  /// May be empty.
  final String title;
  final CoworkKind kind;
  final DateTime changedAt;
  final String? parent, parentTitle;

  /// The name of who last changed it, absent where it is not known.
  final String? editor;
  final CoworkFile? file;
}

/// One page with its words.
class CoworkPage {
  const CoworkPage({
    required this.entry,
    required this.body,
    this.version = 0,
    this.canEdit = false,
  });

  final CoworkEntry entry;

  /// Markdown, as garam keeps it.
  final String body;

  /// What a change is written over.
  final int version;

  /// Whether the person may change its title and words. garam decides
  /// again at each change.
  final bool canEdit;
}

/// The pages that changed last. [partial] says there may be others.
class CoworkRecent {
  const CoworkRecent(this.entries, {this.partial = false});

  final List<CoworkEntry> entries;
  final bool partial;
}

/// The pinned pages, and every page in its place: a parent comes before
/// its children, which are in their order.
class CoworkShelf {
  const CoworkShelf({
    required this.pinned,
    required this.tree,
    this.partial = false,
  });

  final List<CoworkEntry> pinned, tree;

  /// The tree may not hold every page.
  final bool partial;
}

/// One page of the list of files, the latest changed first. [next] reads
/// on, and is null at the end.
class CoworkFiles {
  const CoworkFiles(this.entries, {this.next});

  final List<CoworkEntry> entries;
  final String? next;
}

/// Why something of Cowork is not shown or not saved.
enum CoworkWhy {
  /// garam was not reached.
  offline,

  /// garam answered with something else than what was asked.
  failed,

  /// The page is gone, or the person may not read it any more.
  gone,

  /// The organization has Cowork off.
  off,

  /// The person is in no organization.
  noOrg,

  /// The page is not as it was when a change was written over it, so it
  /// is read again.
  changed,

  /// The person may no longer change the page.
  denied,

  /// garam does not take what was written, as a page that is too long.
  refused,
}

/// What a read or a change throws. It carries no title and no words of a page.
class CoworkRefused implements Exception {
  const CoworkRefused(this.why);

  final CoworkWhy why;

  @override
  String toString() => 'CoworkRefused(${why.name})';
}

/// Where the screens read and change Cowork. Every call throws
/// [CoworkRefused].
abstract interface class CoworkPort {
  /// The organization that is read: the first by name of the person's.
  Future<CoworkOrg> org();

  Future<CoworkRecent> recent(CoworkOrg org);

  Future<CoworkShelf> shelf(CoworkOrg org);

  Future<CoworkFiles> files(CoworkOrg org, {String? after});

  Future<CoworkPage> page(CoworkOrg org, String id);

  /// Changes a page over its [version], and answers the page as it then
  /// stands, with what others wrote elsewhere in it. A field left out is
  /// not changed.
  Future<CoworkPage> change(
    CoworkOrg org,
    String id, {
    required int version,
    String? title,
    String? body,
  });
}
