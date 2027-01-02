import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:url_launcher/url_launcher.dart';

import '../auth/lock_gate.dart';
import '../design/back_arrow.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'cowork_notice.dart';
import 'cowork_port.dart';
import 'cowork_words.dart';
import 'draft_store.dart';
import 'edit_screen.dart';
import 'link_sheet.dart';
import 'page_body.dart';
import 'page_blocks.dart';

/// Opens an address outside the app, and says whether it could.
typedef LinkOpener = Future<bool> Function(Uri url);

Future<bool> openInBrowser(Uri url) =>
    launchUrl(url, mode: LaunchMode.externalApplication);

/// One page as it reads, and the way to change it.
class PageScreen extends StatefulWidget {
  const PageScreen({
    super.key,
    required this.port,
    required this.org,
    required this.id,
    required this.now,
    this.openLink = openInBrowser,
  });

  final CoworkPort port;
  final CoworkOrg org;
  final String id;
  final DateTime Function() now;
  final LinkOpener openLink;

  @override
  State<PageScreen> createState() => _PageScreenState();
}

class _PageScreenState extends State<PageScreen> {
  CoworkPage? _page;
  var _blocks = const <BodyBlock>[];
  CoworkWhy? _why;
  var _shut = false;

  /// Counts the reads, so that only the latest one is taken.
  var _asked = 0;

  /// The page's draft, for the session the screen was opened in.
  DraftSlot? _slot;

  /// Words written here before and not saved.
  KeptDraft? _kept;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _slot ??= Drafts.of(context)?.slot(widget.org.slug, widget.id);
    final shut = LockShut.of(context);
    if (shut == _shut && _asked > 0) return;
    _shut = shut;
    if (shut) {
      _asked++;
      _page = null;
      _blocks = const [];
      _why = null;
      _kept = null;
    } else {
      unawaited(_read());
    }
  }

  Future<void> _read() async {
    final asked = ++_asked;
    try {
      final page = await widget.port.page(widget.org, widget.id);
      final kept = await _readKept(page);
      if (!mounted || asked != _asked) return;
      setState(() {
        _kept = kept;
        _page = page;
        _blocks = readBody(page.body);
        _why = null;
      });
    } on CoworkRefused catch (refused) {
      // Of a page that is gone for the person, their words are what is
      // left to show.
      final kept = await _readKept(null);
      if (!mounted || asked != _asked) return;
      setState(() {
        if (!canRetry(refused.why)) {
          _page = null;
          _blocks = const [];
        }
        _why = refused.why;
        _kept = kept;
      });
    }
  }

  /// The draft kept for the page, dropped where [page] already holds it.
  Future<KeptDraft?> _readKept(CoworkPage? page) async {
    try {
      final kept = await _slot?.read();
      if (kept != null &&
          page != null &&
          kept.title == page.entry.title &&
          kept.body == page.body) {
        await _slot?.drop();
        return null;
      }
      return kept;
    } catch (error) {
      debugPrint('draft unread: ${error.runtimeType}');
      return null;
    }
  }

  Future<void> _dropKept() async {
    final words = Words.of(context);
    final drop = await showDialog<bool>(
      context: context,
      builder: (dialog) => AlertDialog.adaptive(
        content: Text(words.coworkLeaveAsk),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialog).pop(false),
            child: Text(words.cancel),
          ),
          TextButton(
            onPressed: () => Navigator.of(dialog).pop(true),
            child: Text(words.coworkLeave),
          ),
        ],
      ),
    );
    if (drop != true || !mounted) return;
    await _slot?.drop();
    if (mounted) setState(() => _kept = null);
  }

  /// Says that words wait here. Where they will not be sent, they can be
  /// copied.
  Widget _waiting(KeptDraft kept, CoworkPage? page, Words words) {
    final sends = page == null
        ? canRetry(_why ?? CoworkWhy.gone)
        : page.canEdit;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: PageMeasures.side),
      child: Row(
        spacing: PageMeasures.gap,
        children: [
          Expanded(
            child: Text(
              sends ? words.coworkDraftWaiting : words.coworkDraftNotSent,
              style: PageMeasures.byline.style(
                paletteOf(context).mutedForeground,
              ),
            ),
          ),
          if (!sends)
            TextButton(
              onPressed: () => Clipboard.setData(
                ClipboardData(text: '${kept.title}\n\n${kept.body}'),
              ),
              child: Text(words.coworkCopyMine),
            ),
          TextButton(onPressed: _dropKept, child: Text(words.coworkLeave)),
        ],
      ),
    );
  }

  Future<void> _edit(CoworkPage page) async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => EditScreen(
          port: widget.port,
          org: widget.org,
          page: page,
          slot: _slot,
          kept: _kept,
        ),
      ),
    );
    if (mounted && !_shut) await _read();
  }

  Future<void> _follow(String address) async {
    switch (readLink(address)) {
      case PageTarget(:final id):
        await Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => PageScreen(
              port: widget.port,
              org: widget.org,
              id: id,
              now: widget.now,
              openLink: widget.openLink,
            ),
          ),
        );
      case WebTarget(:final url):
        await askToOpen(context, url, widget.openLink);
      case null:
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final page = _page;
    final why = _why;
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SizedBox(
              height: PageMeasures.headerHeight,
              child: Padding(
                padding: const EdgeInsets.only(
                  left: ChatHeaderMeasures.start,
                  right: PageMeasures.side,
                ),
                child: Row(
                  children: [
                    const BackArrow(),
                    const Spacer(),
                    if (page != null && page.entry.kind == CoworkKind.page)
                      page.canEdit
                          ? FilledButton.tonal(
                              onPressed: () => _edit(page),
                              child: Text(words.commentEdit),
                            )
                          : Text(
                              words.coworkViewOnly,
                              style: PageMeasures.byline.style(
                                paletteOf(context).mutedForeground,
                              ),
                            ),
                  ],
                ),
              ),
            ),
            if (page != null && why != null) CoworkStale(staleSays(why, words)),
            if (_kept case final kept?) _waiting(kept, page, words),
            Expanded(
              child: page == null
                  ? why == null
                        ? const Center(
                            child: CircularProgressIndicator.adaptive(),
                          )
                        : CoworkNotice(why, onRetry: _read)
                  : RefreshIndicator.adaptive(
                      onRefresh: _read,
                      child: SelectionArea(child: _words(page, words)),
                    ),
            ),
          ],
        ),
      ),
    );
  }

  /// One builder per block, so only what is in sight is drawn.
  Widget _words(CoworkPage page, Words words) {
    final entry = page.entry;
    final palette = paletteOf(context);
    final file = entry.file;
    final readable =
        entry.kind != CoworkKind.canvas && entry.kind != CoworkKind.room;
    final rows = <WidgetBuilder>[
      (_) => Semantics(
        header: true,
        child: Text(
          titleOf(entry.title, words),
          style: PageMeasures.title.style(palette.foreground),
        ),
      ),
      (_) => Padding(
        padding: const EdgeInsets.only(
          top: PageMeasures.bylineTop,
          bottom: PageMeasures.bodyTop,
        ),
        child: Row(
          spacing: PageMeasures.faceGap,
          children: [
            if (entry.editor case final editor?) ...[
              InitialAvatar(editor, size: PageMeasures.face),
              Flexible(
                child: Text(
                  editor,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: PageMeasures.byline.style(palette.mutedForeground),
                ),
              ),
            ],
            Text(
              changedAgo(entry.changedAt, widget.now(), words),
              style: PageMeasures.byline.style(palette.mutedForeground),
            ),
          ],
        ),
      ),
      if (file != null)
        (_) => PageCard.file(name: file.name, aside: sizeOf(file.bytes)),
      if (!readable)
        (_) => CoworkEmptyPage(words.coworkOnPc)
      else if (_blocks.isEmpty && file == null)
        (_) => CoworkEmptyPage(words.coworkNoWords)
      else
        for (final block in _blocks) (_) => BlockView(block, onLink: _follow),
    ];
    return ListView.builder(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: EdgeInsets.fromLTRB(
        PageMeasures.side,
        PageMeasures.top,
        PageMeasures.side,
        PageMeasures.bottom + MediaQuery.paddingOf(context).bottom,
      ),
      itemCount: rows.length,
      itemBuilder: (context, index) => rows[index](context),
    );
  }
}
