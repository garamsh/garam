import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../auth/lock_gate.dart';
import '../design/back_arrow.dart';
import '../design/choice_buttons.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'cowork_port.dart';
import 'page_blocks.dart';
import 'page_body.dart';
import 'page_draft.dart';
import 'draft_store.dart';
import 'page_edit.dart';

/// How long after the last change it is saved.
const saveAfter = Duration(seconds: 2);

/// How long after a save that did not arrive it is tried again.
const retryAfter = Duration(seconds: 10);

/// Typing in one line within this of the last is undone as one change.
const _oneChange = Duration(seconds: 1);

/// Stands before a field's words, so that a press of delete at their
/// start is told: a phone's keyboard says nothing where there is nothing
/// to delete.
const _start = '\u200b';

/// One page being changed: its title, its headings, words, lists and
/// checks. Everything else of it is drawn and left as it is.
class EditScreen extends StatefulWidget {
  const EditScreen({
    super.key,
    required this.port,
    required this.org,
    required this.page,
    this.slot,
    this.kept,
  });

  final CoworkPort port;
  final CoworkOrg org;
  final CoworkPage page;

  /// Where what is not saved is kept, and what was kept before.
  final DraftSlot? slot;
  final KeptDraft? kept;

  @override
  State<EditScreen> createState() => _EditScreenState();
}

/// The field of one editable block.
class _Field {
  _Field(String words)
    : controller = TextEditingController(text: '$_start$words'),
      last = '$_start$words';

  final TextEditingController controller;
  final focus = FocusNode();

  /// What the field held at its last change.
  String last;

  void dispose() {
    controller.dispose();
    focus.dispose();
  }
}

typedef _Before = ({String title, PageDraft draft});

class _EditScreenState extends State<EditScreen> {
  late final _edit = PageEdit(
    widget.port,
    widget.org,
    widget.page,
    slot: widget.slot,
    kept: widget.kept,
  );
  late final _title = TextEditingController(text: _edit.title);

  /// A field for each block of the draft, and null for a kept one.
  var _fields = <_Field?>[];
  final _undo = <_Before>[];
  Timer? _timer;
  var _replaced = 0;
  var _shut = false;
  var _asking = false;

  /// What the last change was to, and when, for undoing typing as one.
  Object? _typed;
  var _typedAt = DateTime(0);

  /// The block that was written in last.
  _Field? _at;

  @override
  void initState() {
    super.initState();
    _fill();
    _edit.addListener(_changed);
    // Words kept from before go as soon as they can.
    if (_edit.dirty) {
      _timer = Timer(saveAfter, () => unawaited(_edit.save()));
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    _edit
      ..removeListener(_changed)
      ..dispose();
    _title.dispose();
    for (final field in _fields) {
      field?.dispose();
    }
    super.dispose();
  }

  /// The words are not drawn while the app is locked; with nothing left to
  /// save, they are not held either.
  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final shut = LockShut.of(context);
    if (shut == _shut) return;
    _shut = shut;
    if (!shut) {
      // A choice the lock took away is asked again.
      if (_edit.state == EditState.clash) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) unawaited(_ask());
        });
      }
      return;
    }
    FocusManager.instance.primaryFocus?.unfocus();
    if (_edit.dirty) {
      unawaited(_edit.save());
    } else {
      _putAway();
    }
  }

  /// Takes the screen, and what it holds, off the app.
  void _putAway() {
    final route = ModalRoute.of(context)!;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (route.isActive) route.navigator?.removeRoute(route);
    });
  }

  void _fill() {
    final old = _fields;
    _fields = [
      for (final block in _edit.draft.blocks)
        block.editable ? _Field(block.text) : null,
    ];
    _at = null;
    // The frame being drawn may still hold the old fields.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      for (final field in old) {
        field?.dispose();
      }
    });
  }

  void _changed() {
    if (_edit.replaced != _replaced) {
      _replaced = _edit.replaced;
      // Going back past words of others would take them out again.
      _undo.clear();
      _typed = null;
      _title.text = _edit.title;
      _fill();
    }
    _timer?.cancel();
    switch (_edit.state) {
      case EditState.unsaved:
        _timer = Timer(saveAfter, () => unawaited(_edit.save()));
      case EditState.offline || EditState.failed:
        _timer = Timer(retryAfter, () => unawaited(_edit.save()));
      case EditState.clash:
        unawaited(_ask());
      default:
    }
    // Saved behind the lock, nothing of the page is held further.
    if (mounted && _shut && !_edit.dirty) _putAway();
    if (mounted) setState(() {});
  }

  /// Remembers what stands now, before a change of [what].
  void _remember([Object? what]) {
    final now = DateTime.now();
    if (what == null ||
        what != _typed ||
        now.difference(_typedAt) > _oneChange) {
      _undo.add((title: _edit.title, draft: _edit.draft));
    }
    _typed = what;
    _typedAt = now;
  }

  void _back() {
    if (_undo.isEmpty) return;
    final before = _undo.removeLast();
    _typed = null;
    _title.text = before.title;
    _edit.write(title: before.title, draft: before.draft);
    setState(_fill);
  }

  void _titled(String title) {
    if (title == _edit.title) return;
    _remember(_title);
    _edit.write(title: title);
  }

  void _focusOn(int at, int offset) {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || at >= _fields.length) return;
      final field = _fields[at];
      if (field == null) return;
      field.focus.requestFocus();
      field.controller.selection = TextSelection.collapsed(
        offset: offset + _start.length,
      );
    });
  }

  void _typedIn(_Field field, String value) {
    final at = _fields.indexOf(field);
    if (at < 0) return;
    final last = field.last;
    field.last = value;
    if (!value.startsWith(_start)) {
      final deleted = value == last.substring(_start.length);
      field.controller.value = TextEditingValue(
        text: field.last = '$_start$value',
        selection: TextSelection.collapsed(offset: _start.length),
      );
      if (deleted) {
        _joinUp(at);
        return;
      }
    }
    final words = field.last.substring(_start.length);
    final block = _edit.draft.blocks[at];
    if (words == block.text) return;
    if (_breaks(words) > _breaks(block.text)) {
      _split(at, words);
      return;
    }
    _remember(field);
    _edit.write(draft: _edit.draft.change(at, text: words));
  }

  static int _breaks(String words) => '\n'.allMatches(words).length;

  /// A line break that was typed or pasted makes new blocks; the breaks
  /// that were in the block already stay in it.
  void _split(int at, String words) {
    final block = _edit.draft.blocks[at];
    final was = block.text;
    var head = 0;
    while (head < was.length &&
        head < words.length &&
        was[head] == words[head]) {
      head++;
    }
    var tail = 0;
    while (tail < was.length - head &&
        tail < words.length - head &&
        was[was.length - 1 - tail] == words[words.length - 1 - tail]) {
      tail++;
    }
    final parts = words.substring(head, words.length - tail).split('\n');
    parts.first = words.substring(0, head) + parts.first;
    final caret = parts.last.length;
    parts.last += words.substring(words.length - tail);

    _remember();
    // Enter on an empty line of a list ends the list.
    if (was.isEmpty && words == '\n' && block.kind.isList) {
      _edit.write(
        draft: _edit.draft.change(at, kind: DraftKind.paragraph, text: ''),
      );
      setState(_fill);
      _focusOn(at, 0);
      return;
    }
    final kind = block.kind.isHeading ? DraftKind.paragraph : block.kind;
    var draft = _edit.draft.change(at, text: parts.first);
    for (var i = 1; i < parts.length; i++) {
      draft = draft.insert(at + i, kind, text: parts[i]);
    }
    _edit.write(draft: draft);
    setState(_fill);
    _focusOn(at + parts.length - 1, caret);
  }

  /// Delete at the start of a block: a heading or a list's line becomes
  /// words, and words join the block above where that one can be written.
  void _joinUp(int at) {
    final block = _edit.draft.blocks[at];
    if (block.kind != DraftKind.paragraph) {
      _remember();
      _edit.write(draft: _edit.draft.change(at, kind: DraftKind.paragraph));
      setState(_fill);
      _focusOn(at, 0);
      return;
    }
    if (at == 0) return;
    final above = _edit.draft.blocks[at - 1];
    if (!above.editable) {
      if (block.text.isEmpty) {
        _remember();
        _edit.write(draft: _edit.draft.remove(at));
        setState(_fill);
      }
      return;
    }
    _remember();
    _edit.write(
      draft: _edit.draft
          .change(at - 1, text: above.text + block.text)
          .remove(at),
    );
    setState(_fill);
    _focusOn(at - 1, above.text.length);
  }

  /// A line to write in at the end, where the last block takes no words.
  void _atEnd() {
    final blocks = _edit.draft.blocks;
    if (blocks.isEmpty || !blocks.last.editable) {
      _remember();
      _edit.write(
        draft: _edit.draft.insert(blocks.length, DraftKind.paragraph),
      );
      setState(_fill);
    }
    final last = _edit.draft.blocks.length - 1;
    _focusOn(last, _edit.draft.blocks[last].text.length);
  }

  void _kind(DraftKind Function(DraftKind kind) next) {
    final field = _at;
    if (field == null) return;
    final at = _fields.indexOf(field);
    if (at < 0) return;
    _remember();
    final kind = next(_edit.draft.blocks[at].kind);
    _edit.write(draft: _edit.draft.change(at, kind: kind));
    setState(() {});
  }

  void _check(int at) {
    _remember();
    final done = _edit.draft.blocks[at].checked;
    _edit.write(draft: _edit.draft.change(at, checked: !done));
    setState(() {});
  }

  Future<void> _ask() async {
    // Read once: the sheet is drawn again while it closes, by when the
    // choice has been taken.
    final clash = _edit.clash;
    if (_asking || _shut || clash == null) return;
    _asking = true;
    FocusManager.instance.primaryFocus?.unfocus();
    final mine = await showModalBottomSheet<bool>(
      context: context,
      isScrollControlled: true,
      enableDrag: false,
      builder: (_) => _ClashSheet(clash),
    );
    _asking = false;
    if (mine != null && mounted) await _edit.keep(mine: mine);
  }

  Future<void> _done() async {
    if (_edit.state == EditState.clash) return _ask();
    final saved = await _edit.save();
    if (saved && mounted) Navigator.of(context).pop();
  }

  /// Leaving saves first. Words that cannot be saved stay, locked, for
  /// later, and where they cannot, the person is asked before they go.
  Future<void> _leave() async {
    if (await _edit.save()) {
      if (mounted) Navigator.of(context).pop();
      return;
    }
    if (!_edit.closed && await _isKept()) {
      if (mounted) Navigator.of(context).pop();
      return;
    }
    if (!mounted || _shut) return;
    final words = Words.of(context);
    final leave = await showDialog<bool>(
      context: context,
      builder: (dialog) => AlertDialog.adaptive(
        content: Text(words.coworkLeaveAsk),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialog).pop(false),
            child: Text(words.coworkStay),
          ),
          TextButton(
            onPressed: () => Navigator.of(dialog).pop(true),
            child: Text(words.coworkLeave),
          ),
        ],
      ),
    );
    if (leave != true || !mounted) return;
    await widget.slot?.drop();
    if (mounted) Navigator.of(context).pop();
  }

  /// Whether what is written here is on the phone as it stands.
  Future<bool> _isKept() async {
    try {
      final kept = await widget.slot?.read();
      return kept != null &&
          kept.title == _edit.title &&
          kept.body == _edit.draft.write();
    } catch (error) {
      debugPrint('draft unread: ${error.runtimeType}');
      return false;
    }
  }

  Future<void> _copy() => Clipboard.setData(
    ClipboardData(text: '${_edit.title}\n\n${_edit.draft.write()}'),
  );

  String _says(Words words) => switch (_edit.state) {
    EditState.saved => words.coworkSaved,
    EditState.saving => words.coworkSaving,
    EditState.unsaved => words.coworkUnsaved,
    EditState.offline => words.coworkSaveOffline,
    EditState.failed => words.coworkSaveFailed,
    EditState.refused => words.coworkSaveRefused,
    EditState.clash => words.coworkSaveClash,
    EditState.denied => words.coworkSaveDenied,
    EditState.gone => words.coworkSaveGone,
  };

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return PopScope(
      canPop: !_edit.dirty,
      onPopInvokedWithResult: (popped, _) {
        if (!popped) unawaited(_leave());
      },
      child: Scaffold(
        body: _shut
            ? const SizedBox.expand()
            : SafeArea(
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
                          spacing: PageMeasures.gap,
                          children: [
                            const BackArrow(),
                            Expanded(
                              child: Semantics(
                                liveRegion: true,
                                child: Text(
                                  _says(words),
                                  maxLines: 2,
                                  style: PageMeasures.byline.style(
                                    palette.mutedForeground,
                                  ),
                                ),
                              ),
                            ),
                            if (_edit.closed)
                              FilledButton(
                                onPressed: _copy,
                                child: Text(words.coworkCopyMine),
                              )
                            else
                              FilledButton(
                                onPressed: _done,
                                child: Text(words.coworkDone),
                              ),
                          ],
                        ),
                      ),
                    ),
                    Expanded(child: _page(words)),
                    if (!_edit.closed) _tools(words),
                  ],
                ),
              ),
      ),
    );
  }

  Widget _page(Words words) {
    final palette = paletteOf(context);
    final blocks = _edit.draft.blocks;
    return ListView.builder(
      padding: const EdgeInsets.symmetric(horizontal: PageMeasures.side),
      itemCount: blocks.length + 2,
      itemBuilder: (context, index) {
        if (index == 0) {
          return Padding(
            padding: const EdgeInsets.only(bottom: PageMeasures.bodyTop),
            child: TextField(
              controller: _title,
              readOnly: _edit.closed,
              maxLength: 100,
              maxLines: null,
              textInputAction: TextInputAction.next,
              onChanged: _titled,
              style: PageMeasures.title.style(palette.foreground),
              decoration: InputDecoration.collapsed(
                hintText: words.coworkTitleHint,
              ).copyWith(counterText: ''),
            ),
          );
        }
        if (index == blocks.length + 1) {
          return GestureDetector(
            behavior: HitTestBehavior.opaque,
            onTap: _edit.closed ? null : _atEnd,
            child: SizedBox(
              height: 160,
              child: blocks.isEmpty
                  ? Text(
                      words.coworkWriteHint,
                      style: PageMeasures.text.style(palette.mutedForeground),
                    )
                  : null,
            ),
          );
        }
        final at = index - 1;
        final block = blocks[at];
        final field = _fields[at];
        if (field == null) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final kept in readBody(block.source))
                BlockView(kept, onLink: (_) {}),
            ],
          );
        }
        return _line(at, block, field, words);
      },
    );
  }

  Widget _line(int at, DraftBlock block, _Field field, Words words) {
    final palette = paletteOf(context);
    final spec = switch (block.kind) {
      DraftKind.heading1 => PageMeasures.h1,
      DraftKind.heading2 => PageMeasures.h2,
      DraftKind.heading3 => PageMeasures.h3,
      DraftKind.paragraph => PageMeasures.text,
      _ => PageMeasures.line,
    };
    final done = block.kind == DraftKind.todo && block.checked;
    final text = Focus(
      onFocusChange: (focused) {
        if (focused) setState(() => _at = field);
      },
      child: TextField(
        controller: field.controller,
        focusNode: field.focus,
        readOnly: _edit.closed,
        maxLines: null,
        keyboardType: TextInputType.multiline,
        onChanged: (value) => _typedIn(field, value),
        style: done
            ? spec
                  .style(palette.mutedForeground)
                  .copyWith(decoration: TextDecoration.lineThrough)
            : spec.style(palette.foreground),
        decoration: const InputDecoration.collapsed(hintText: ''),
      ),
    );
    if (!block.kind.isList) {
      return Padding(
        padding: block.kind.isHeading
            ? const EdgeInsets.only(
                top: PageMeasures.headingTop,
                bottom: PageMeasures.headingBottom,
              )
            : const EdgeInsets.symmetric(vertical: PageMeasures.gap / 2),
        child: text,
      );
    }
    final Widget mark = switch (block.kind) {
      DraftKind.todo => Semantics(
        button: true,
        child: InkResponse(
          onTap: _edit.closed ? null : () => _check(at),
          child: SizedBox.square(
            dimension: ChatHeaderMeasures.button,
            child: Center(child: CheckMark(block.checked)),
          ),
        ),
      ),
      _ => SizedBox(
        width: ChatHeaderMeasures.button,
        child: Text(
          block.kind == DraftKind.number
              ? RegExp(r'\d+\.').stringMatch(block.source) ?? '1.'
              : '•',
          textAlign: TextAlign.center,
          style: PageMeasures.line.style(palette.foreground),
        ),
      ),
    };
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: ChatHeaderMeasures.button),
      child: Row(
        children: [
          mark,
          Expanded(child: text),
        ],
      ),
    );
  }

  /// The tools above the keyboard.
  Widget _tools(Words words) {
    final palette = paletteOf(context);
    Widget tool(String label, Widget child, VoidCallback? onTap) => Semantics(
      container: true,
      button: true,
      enabled: onTap != null,
      label: label,
      excludeSemantics: true,
      onTap: onTap,
      child: InkResponse(
        onTap: onTap,
        // A press keeps the keyboard and the line it is for.
        canRequestFocus: false,
        child: SizedBox.square(
          dimension: ChatHeaderMeasures.button,
          child: Center(child: child),
        ),
      ),
    );
    Widget icon(LineIcon icon) =>
        Line(icon, size: ChatHeaderMeasures.icon, color: palette.foreground);
    final on = _at != null;
    return Padding(
      padding: const EdgeInsets.fromLTRB(14, 4, 14, 8),
      child: Material(
        color: palette.muted,
        borderRadius: BorderRadius.circular(26),
        child: SizedBox(
          height: 52,
          child: Row(
            children: [
              const SizedBox(width: PageMeasures.gap),
              tool(
                words.coworkHeadingTool,
                Text('H', style: PageMeasures.h3.style(palette.foreground)),
                on
                    ? () => _kind(
                        (kind) => switch (kind) {
                          DraftKind.heading1 => DraftKind.heading2,
                          DraftKind.heading2 => DraftKind.heading3,
                          DraftKind.heading3 => DraftKind.paragraph,
                          _ => DraftKind.heading1,
                        },
                      )
                    : null,
              ),
              tool(
                words.coworkListTool,
                icon(LineIcon.list),
                on
                    ? () => _kind(
                        (kind) => switch (kind) {
                          DraftKind.bullet => DraftKind.number,
                          DraftKind.number => DraftKind.paragraph,
                          _ => DraftKind.bullet,
                        },
                      )
                    : null,
              ),
              tool(
                words.coworkCheckTool,
                icon(LineIcon.check),
                on
                    ? () => _kind(
                        (kind) => kind == DraftKind.todo
                            ? DraftKind.paragraph
                            : DraftKind.todo,
                      )
                    : null,
              ),
              const Spacer(),
              tool(
                words.coworkUndoTool,
                icon(LineIcon.undo),
                _undo.isEmpty ? null : _back,
              ),
              tool(
                words.coworkKeyboardTool,
                icon(LineIcon.chevronDown),
                () => FocusManager.instance.primaryFocus?.unfocus(),
              ),
              const SizedBox(width: PageMeasures.gap),
            ],
          ),
        ),
      ),
    );
  }
}

/// Both texts of the places two people changed, and the choice.
class _ClashSheet extends StatefulWidget {
  const _ClashSheet(this.clash);

  final EditClash clash;

  @override
  State<_ClashSheet> createState() => _ClashSheetState();
}

class _ClashSheetState extends State<_ClashSheet> {
  /// Its words are of the page, which the lock drops.
  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (LockShut.of(context)) {
      final route = ModalRoute.of(context)!;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (route.isActive) route.navigator?.removeRoute(route);
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final clash = widget.clash;
    final places = [?clash.title, ...clash.places];
    Widget side(String name, Iterable<String> texts) => Container(
      padding: const EdgeInsets.only(left: PageMeasures.boxPad),
      decoration: BoxDecoration(
        border: Border(
          left: BorderSide(color: palette.input, width: PageMeasures.quoteBar),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(name, style: PageMeasures.byline.style(palette.mutedForeground)),
          for (final text in texts)
            Text(
              text.isEmpty ? words.coworkRemoved : text,
              style: PageMeasures.text.style(palette.foreground),
            ),
        ],
      ),
    );
    return PopScope(
      canPop: false,
      child: SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.sizeOf(context).height * 0.8,
          ),
          child: Padding(
            padding: const EdgeInsets.all(PageMeasures.side),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              mainAxisSize: MainAxisSize.min,
              spacing: PageMeasures.gap,
              children: [
                Semantics(
                  header: true,
                  child: Text(switch (clash.editor) {
                    final name? => words.coworkClashBy(name),
                    null => words.coworkClash,
                  }, style: PageMeasures.h3.style(palette.foreground)),
                ),
                Flexible(
                  child: SingleChildScrollView(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      spacing: PageMeasures.gap,
                      children: [
                        side(words.coworkTheirs, places.map((p) => p.theirs)),
                        side(words.coworkMine, places.map((p) => p.mine)),
                      ],
                    ),
                  ),
                ),
                // The two weigh the same: neither is the expected one.
                ChoiceButtons(tall: true, [
                  (
                    label: words.coworkKeepTheirs,
                    primary: false,
                    onPressed: () async => Navigator.of(context).pop(false),
                  ),
                  (
                    label: words.coworkKeepMine,
                    primary: false,
                    onPressed: () async => Navigator.of(context).pop(true),
                  ),
                ]),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
