/// One page being changed by the person, and its saving. What is saved
/// goes over the version it was written over, so that nothing others
/// wrote is lost: garam puts the two together, and where both changed
/// one place the person is asked.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';

import 'cowork_port.dart';
import 'draft_store.dart';
import 'page_draft.dart';
import 'page_merge.dart';

/// Where what was written stands.
enum EditState {
  saved,

  /// Written and not sent yet.
  unsaved,
  saving,

  /// Not saved: garam was not reached.
  offline,

  /// Not saved: garam answered with something else than what was asked.
  failed,

  /// Not saved: garam does not take it as it is.
  refused,

  /// Not saved until the person chooses between two texts.
  clash,

  /// Not saved, and it will not be: the person may no longer change the
  /// page.
  denied,

  /// Not saved, and it will not be: the page is gone for the person.
  gone,
}

/// The places the person and others both changed.
typedef EditClash = ({
  List<MergePlace> places,

  /// The two titles, where both changed the title.
  MergePlace? title,

  /// The name of who changed the page last, absent where not known.
  String? editor,
  DateTime changedAt,
});

/// A page's title and body as garam had them at one version.
typedef _Kept = ({String title, String body, int version});

/// How many times in a row a save meets a newer version before it is
/// given up for now.
const staleTries = 3;

class PageEdit extends ChangeNotifier {
  /// With [kept], goes on from words written before and not saved. Each
  /// change is kept in [slot] until it is saved.
  PageEdit(
    this._port,
    this._org,
    CoworkPage page, {
    this._slot,
    KeptDraft? kept,
  }) : _id = page.entry.id,
       _base = kept == null
           ? _keptOf(page)
           : (
               title: kept.baseTitle,
               body: kept.baseBody,
               version: kept.version,
             ),
       _title = kept?.title ?? page.entry.title,
       _draft = PageDraft.read(kept?.body ?? page.body) {
    if (dirty) _state = EditState.unsaved;
  }

  final DraftSlot? _slot;

  final CoworkPort _port;
  final CoworkOrg _org;
  final String _id;

  /// What the changes are written over.
  _Kept _base;
  String _title;
  PageDraft _draft;
  var _state = EditState.saved;
  var _replaced = 0;

  /// What was sent over [_base] and got no answer, the latest last: garam
  /// may have taken any of it.
  final _unanswered = <({String title, String body})>[];
  ({_Kept base, CoworkPage theirs})? _clashed;
  Future<bool>? _saving;
  var _disposed = false;

  String get title => _title;
  PageDraft get draft => _draft;
  EditState get state => _state;

  /// Counts the times words of others came into [title] or [draft], so
  /// that a screen reads them again.
  int get replaced => _replaced;

  /// Whether something written here is not in garam.
  bool get dirty => _title != _base.title || _draft.write() != _base.body;

  /// Whether nothing written from now on can be saved.
  bool get closed => _state == EditState.denied || _state == EditState.gone;

  EditClash? get clash {
    final clashed = _clashed;
    if (clashed == null) return null;
    final (:base, :theirs) = clashed;
    return (
      places: BodyMerge(base.body, _draft.write(), theirs.body).places,
      title: _titlesClash(base, theirs)
          ? (theirs: theirs.entry.title, mine: _title)
          : null,
      editor: theirs.entry.editor,
      changedAt: theirs.entry.changedAt,
    );
  }

  /// What the person wrote.
  void write({String? title, PageDraft? draft}) {
    _title = title ?? _title;
    _draft = draft ?? _draft;
    _keepLocked();
    if (!closed && _state != EditState.clash && _saving == null) {
      _say(dirty ? EditState.unsaved : EditState.saved);
    }
  }

  /// Sends what is not in garam yet, and says whether all of it is.
  Future<bool> save() {
    if (closed || _state == EditState.clash) return Future.value(false);
    return _saving ??= _send().whenComplete(() => _saving = null);
  }

  /// Takes my words or theirs at the places both changed, keeps what
  /// else each changed, and saves that.
  Future<bool> keep({required bool mine}) {
    final clashed = _clashed;
    if (clashed == null) return save();
    final (:base, :theirs) = clashed;
    final body = BodyMerge(base.body, _draft.write(), theirs.body);
    final title = _titlesClash(base, theirs)
        ? (mine ? _title : theirs.entry.title)
        : _titleOver(base, theirs);
    _clashed = null;
    _take(theirs, title, body.take(mine: mine));
    _say(dirty ? EditState.unsaved : EditState.saved);
    return save();
  }

  Future<bool> _send() async {
    var stale = 0;
    while (dirty) {
      if (_disposed) return false;
      final sent = (
        title: _title,
        body: _draft.write(),
        version: _base.version,
      );
      _say(EditState.saving);
      try {
        final page = await _port.change(
          _org,
          _id,
          version: sent.version,
          title: sent.title == _base.title ? null : sent.title,
          body: sent.body == _base.body ? null : sent.body,
        );
        // The answer holds what was sent, and what others wrote
        // meanwhile. What was typed since it was sent goes on top.
        if (!_join(sent, page)) return false;
        stale = 0;
      } on CoworkRefused catch (refused) {
        if (refused.why == CoworkWhy.offline ||
            refused.why == CoworkWhy.failed) {
          _unanswered.add((title: sent.title, body: sent.body));
        }
        if (refused.why != CoworkWhy.changed || ++stale > staleTries) {
          return _stop(refused.why);
        }
        final CoworkPage theirs;
        try {
          theirs = await _port.page(_org, _id);
        } on CoworkRefused catch (unread) {
          return _stop(unread.why);
        }
        if (!theirs.canEdit) return _stop(CoworkWhy.denied);
        if (!_join(_landed(theirs) ?? _base, theirs)) return false;
      }
    }
    _say(EditState.saved);
    return true;
  }

  /// The latest unanswered send that [theirs] holds, as what is written
  /// over from here: what differs from it is not another's writing over
  /// the person's own.
  _Kept? _landed(CoworkPage theirs) {
    for (final sent in _unanswered.reversed) {
      final held = BodyMerge(_base.body, sent.body, theirs.body);
      if ((sent.title == _base.title || sent.title == theirs.entry.title) &&
          !held.clashes &&
          held.take(mine: true) == theirs.body) {
        return (title: sent.title, body: sent.body, version: theirs.version);
      }
    }
    return null;
  }

  /// Puts [theirs] under what is written here, which was written over
  /// [base]. False where the person has to choose first.
  bool _join(_Kept base, CoworkPage theirs) {
    final body = BodyMerge(base.body, _draft.write(), theirs.body);
    if (body.clashes || _titlesClash(base, theirs)) {
      _clashed = (base: base, theirs: theirs);
      _say(EditState.clash);
      return false;
    }
    _take(theirs, _titleOver(base, theirs), body.take(mine: true));
    return true;
  }

  bool _titlesClash(_Kept base, CoworkPage theirs) =>
      _title != base.title &&
      theirs.entry.title != base.title &&
      _title != theirs.entry.title;

  /// The title where at most one side changed it.
  String _titleOver(_Kept base, CoworkPage theirs) =>
      _title == base.title ? theirs.entry.title : _title;

  void _take(CoworkPage theirs, String title, String body) {
    _base = _keptOf(theirs);
    _unanswered.clear();
    if (title == _title && body == _draft.write()) return;
    _title = title;
    _draft = PageDraft.read(body);
    _replaced++;
  }

  bool _stop(CoworkWhy why) {
    _say(switch (why) {
      CoworkWhy.offline => EditState.offline,
      CoworkWhy.refused => EditState.refused,
      CoworkWhy.denied || CoworkWhy.off => EditState.denied,
      CoworkWhy.gone || CoworkWhy.noOrg => EditState.gone,
      CoworkWhy.failed || CoworkWhy.changed => EditState.failed,
    });
    return false;
  }

  /// Keeps what is not saved, and drops it once it is. A page that takes
  /// nothing more keeps what it had until the person has seen it.
  void _keepLocked() {
    final slot = _slot;
    if (slot == null || _disposed || closed) return;
    unawaited(
      dirty
          ? slot.write((
              baseTitle: _base.title,
              baseBody: _base.body,
              version: _base.version,
              title: _title,
              body: _draft.write(),
            ))
          : slot.drop(),
    );
  }

  void _say(EditState state) {
    _keepLocked();
    _state = state;
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }

  static _Kept _keptOf(CoworkPage page) =>
      (title: page.entry.title, body: page.body, version: page.version);
}
