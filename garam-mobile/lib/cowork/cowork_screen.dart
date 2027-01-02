import 'dart:async';

import 'package:flutter/material.dart';

import '../auth/lock_gate.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/screen_header.dart';
import '../design/segments.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'cowork_notice.dart';
import 'cowork_port.dart';
import 'cowork_rows.dart';
import 'cowork_words.dart';
import 'page_screen.dart';

enum _Side { recent, pages, files }

/// The organization's Cowork: what changed last, the pages in their tree
/// and the files. It is read when it is shown, and what was read is held
/// by this screen alone until it is left, signed out of or locked.
class CoworkScreen extends StatefulWidget {
  const CoworkScreen({
    super.key,
    required this.port,
    required this.now,
    required this.scroll,
    required this.shown,
    required this.onOpenSettings,
  });

  final CoworkPort port;
  final DateTime Function() now;
  final ScrollController scroll;

  /// Whether this tab is the one in front.
  final bool shown;
  final VoidCallback onOpenSettings;

  @override
  State<CoworkScreen> createState() => _CoworkScreenState();
}

class _CoworkScreenState extends State<CoworkScreen> {
  var _side = _Side.recent;
  CoworkOrg? _org;
  CoworkRecent? _recent;
  CoworkShelf? _shelf;
  CoworkFiles? _files;

  /// Why the shown side could not be read the last time.
  CoworkWhy? _why;

  /// The folders and pages that are open, told apart by whether they are
  /// open under the pinned ones.
  final _open = <(String, bool)>{};
  var _shut = false;
  var _reading = false;

  /// Counts the reads, so that only the latest one is taken.
  var _asked = 0;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final shut = LockShut.of(context);
    final first = _asked == 0;
    if (shut == _shut && !first) return;
    _shut = shut;
    if (shut) {
      _forget();
    } else if (widget.shown) {
      unawaited(_read());
    }
  }

  @override
  void didUpdateWidget(CoworkScreen old) {
    super.didUpdateWidget(old);
    if (widget.shown && !old.shown && !_shut) unawaited(_read());
  }

  /// Drops all that was read, and what is on its way.
  void _forget() {
    _asked++;
    _org = null;
    _recent = null;
    _shelf = null;
    _files = null;
    _why = null;
    _reading = false;
    _open.clear();
  }

  Future<void> _read() async {
    final asked = ++_asked;
    final side = _side;
    _reading = true;
    try {
      final org = await widget.port.org();
      if (!mounted || asked != _asked) return;
      // What was read of another organization is not shown under this one.
      if (_org != null && _org!.slug != org.slug) {
        _recent = null;
        _shelf = null;
        _files = null;
        _open.clear();
      }
      _org = org;
      final Object read = switch (side) {
        _Side.recent => await widget.port.recent(org),
        _Side.pages => await widget.port.shelf(org),
        _Side.files => await widget.port.files(org),
      };
      if (!mounted || asked != _asked) return;
      setState(() {
        switch (read) {
          case final CoworkRecent recent:
            _recent = recent;
          case final CoworkShelf shelf:
            _shelf = shelf;
          case final CoworkFiles files:
            _files = files;
        }
        _why = null;
        _reading = false;
      });
    } on CoworkRefused catch (refused) {
      if (!mounted || asked != _asked) return;
      setState(() => _refused(refused.why));
    }
  }

  Future<void> _more() async {
    final org = _org;
    final held = _files;
    final after = held?.next;
    if (org == null || held == null || after == null || _reading) return;
    final asked = ++_asked;
    _reading = true;
    try {
      final more = await widget.port.files(org, after: after);
      if (!mounted || asked != _asked) return;
      setState(() {
        _files = CoworkFiles([
          ...held.entries,
          ...more.entries,
        ], next: more.next);
        _why = null;
        _reading = false;
      });
    } on CoworkRefused catch (refused) {
      if (!mounted || asked != _asked) return;
      setState(() => _refused(refused.why));
    }
  }

  /// Only what could not be asked for leaves what was read.
  void _refused(CoworkWhy why) {
    if (!canRetry(why)) {
      _recent = null;
      _shelf = null;
      _files = null;
    }
    _why = why;
    _reading = false;
  }

  void _choose(int index) {
    final side = _Side.values[index];
    if (side == _side) return;
    setState(() {
      _side = side;
      _why = null;
    });
    if (widget.scroll.hasClients) widget.scroll.jumpTo(0);
    unawaited(_read());
  }

  void _openPage(String id) {
    final org = _org;
    if (org == null) return;
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) =>
            PageScreen(port: widget.port, org: org, id: id, now: widget.now),
      ),
    );
  }

  void _toggle((String, bool) at) =>
      setState(() => _open.contains(at) ? _open.remove(at) : _open.add(at));

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final why = _why;
    final (rows, empty) = _rows(words);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ScreenHeader(
          words.tabCowork,
          action: IconButton(
            onPressed: widget.onOpenSettings,
            tooltip: words.settings,
            icon: Line(
              LineIcon.settings,
              size: HeaderMeasures.icon,
              color: palette.mutedForeground,
            ),
          ),
        ),
        MediaQuery.withClampedTextScaling(
          maxScaleFactor: HeaderMeasures.maxTextScale,
          child: Segments(
            top: CoworkMeasures.segmentsTop,
            bottom: 0,
            labels: [
              words.coworkRecent,
              words.coworkPages,
              words.coworkFilesTab,
            ],
            chosen: _side.index,
            onChoose: _choose,
          ),
        ),
        if (why != null && rows != null) CoworkStale(staleSays(why, words)),
        Expanded(
          child: switch (rows) {
            null when why != null => CoworkNotice(why, onRetry: _read),
            // A ring turns only where something is being read.
            null when widget.shown && !_shut => const Center(
              child: CircularProgressIndicator.adaptive(),
            ),
            null => const SizedBox.shrink(),
            _ => RefreshIndicator.adaptive(
              onRefresh: _read,
              child: ListView.builder(
                controller: widget.scroll,
                physics: const AlwaysScrollableScrollPhysics(),
                padding: EdgeInsets.only(
                  bottom:
                      ChatRowMeasures.listBottom +
                      MediaQuery.paddingOf(context).bottom,
                ),
                itemCount: rows.isEmpty ? 1 : rows.length,
                itemBuilder: (context, index) =>
                    rows.isEmpty ? CoworkEmpty(empty) : rows[index](context),
              ),
            ),
          },
        ),
      ],
    );
  }

  /// The rows of the shown side, each built only when it is in sight, or
  /// null where nothing of it has been read. With them, what to say where
  /// there are none.
  (List<WidgetBuilder>?, String) _rows(Words words) {
    final now = widget.now();
    switch (_side) {
      case _Side.recent:
        final recent = _recent;
        if (recent == null) return (null, '');
        return (
          [
            ..._byDay(recent.entries, now, words, (entry) {
              return (
                under: entry.parentTitle ?? words.coworkPageLabel,
                aside: entry.editor,
              );
            }),
            if (recent.partial) (_) => CoworkFootnote(words.coworkPartial),
          ],
          words.coworkNoRecent,
        );
      case _Side.files:
        final files = _files;
        if (files == null) return (null, '');
        return (
          [
            ..._byDay(files.entries, now, words, (entry) {
              final file = entry.file;
              return (
                under: entry.parentTitle ?? '',
                aside: file == null ? null : sizeOf(file.bytes),
              );
            }),
            if (files.next != null)
              (context) {
                final why = _why;
                if (why != null) {
                  return CoworkNotice(why, onRetry: _more);
                }
                // Reached the end of what is held.
                WidgetsBinding.instance.addPostFrameCallback((_) {
                  if (mounted) unawaited(_more());
                });
                return const Padding(
                  padding: EdgeInsets.all(CoworkMeasures.side),
                  child: Center(child: CircularProgressIndicator.adaptive()),
                );
              },
          ],
          words.coworkNoFiles,
        );
      case _Side.pages:
        final shelf = _shelf;
        if (shelf == null) return (null, '');
        return (_tree(shelf, words), words.coworkNoPages);
    }
  }

  List<WidgetBuilder> _byDay(
    List<CoworkEntry> entries,
    DateTime now,
    Words words,
    ({String under, String? aside}) Function(CoworkEntry) lines,
  ) {
    final rows = <WidgetBuilder>[];
    String? head;
    for (final entry in entries) {
      final day = dayHead(entry.changedAt, now, words);
      if (day != head) {
        head = day;
        rows.add((_) => CoworkHead(day));
      }
      rows.add((_) {
        final (:under, :aside) = lines(entry);
        return CoworkRow(
          key: ValueKey(entry.id),
          icon: iconOf(entry),
          title: titleOf(entry.file?.name ?? entry.title, words),
          time: changedAgo(entry.changedAt, now, words),
          under: under,
          aside: aside,
          onTap: () => _openPage(entry.id),
        );
      });
    }
    return rows;
  }

  List<WidgetBuilder> _tree(CoworkShelf shelf, Words words) {
    final under = <String?, List<CoworkEntry>>{};
    final known = {for (final entry in shelf.tree) entry.id};
    for (final entry in shelf.tree) {
      // A page whose parent is not listed stands at the top.
      final parent = known.contains(entry.parent) ? entry.parent : null;
      (under[parent] ??= []).add(entry);
    }
    final rows = <WidgetBuilder>[];
    void add(CoworkEntry entry, int depth, {bool pinned = false}) {
      final folder = entry.kind == CoworkKind.folder;
      final holds = folder || under.containsKey(entry.id);
      final at = (entry.id, pinned);
      final open = _open.contains(at);
      rows.add(
        (_) => CoworkTreeRow(
          key: ValueKey((entry.id, pinned)),
          icon: iconOf(entry),
          title: titleOf(entry.title, words),
          depth: depth,
          open: holds ? open : null,
          onTap: folder ? () => _toggle(at) : () => _openPage(entry.id),
          onToggle: () => _toggle(at),
        ),
      );
      if (!open) return;
      for (final child in under[entry.id] ?? const <CoworkEntry>[]) {
        add(child, depth + 1, pinned: pinned);
      }
    }

    if (shelf.pinned.isNotEmpty) {
      rows.add((_) => CoworkHead(words.coworkPinned));
      for (final entry in shelf.pinned) {
        add(entry, 0, pinned: true);
      }
    }
    if (shelf.tree.isNotEmpty) {
      rows.add((_) => CoworkHead(words.coworkPages));
      for (final entry in under[null] ?? const <CoworkEntry>[]) {
        add(entry, 0);
      }
    }
    if (shelf.partial) {
      rows.add((_) => CoworkFootnote(words.coworkPartial));
    }
    return rows;
  }
}
