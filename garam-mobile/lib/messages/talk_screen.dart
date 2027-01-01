/// A conversation between the person and one other: what was exchanged,
/// and a box to answer in.
library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../auth/lock_gate.dart';
import '../design/back_arrow.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_sheets.dart';
import 'draft.dart';
import 'face.dart';
import 'messages_port.dart';

/// When a message was sent: the time today, else the day before it.
String messageTime(DateTime at, DateTime now, Words words) {
  final locale = words.localeName;
  final time = DateFormat.Hm(locale).format(at);
  final day = DateTime(at.year, at.month, at.day);
  if (day == DateTime(now.year, now.month, now.day)) return time;
  if (day == DateTime(now.year, now.month, now.day - 1)) {
    return '${words.yesterday} $time';
  }
  final date = at.year == now.year
      ? DateFormat.Md(locale)
      : DateFormat.yMd(locale);
  return '${date.format(at)} $time';
}

class TalkScreen extends StatefulWidget {
  const TalkScreen({
    super.key,
    required this.messages,
    required this.org,
    required this.orgName,
    required this.other,
    required this.draft,
    required this.now,
  });

  final MessagesPort messages;
  final String org, orgName;

  /// The address of whom it is with.
  final String other;

  /// The reply, held by the caller so that closing keeps it and sending
  /// it again sends one.
  final MessageDraft draft;
  final DateTime Function() now;

  @override
  State<TalkScreen> createState() => _TalkScreenState();
}

class _TalkScreenState extends State<TalkScreen> {
  final _focus = FocusNode();
  late final AppLifecycleListener _resumes;

  /// What is held of the conversation, by ID.
  final _held = <String, DirectMessage>{};

  /// The latest answer, which says whom it is with.
  Talk? _talk;
  String? _older;
  String? _me;
  MessagesUnread? _unread;
  var _olderUnread = false;
  var _readingOlder = false;
  var _composing = false;
  var _shut = false;
  var _asked = 0;

  @override
  void initState() {
    super.initState();
    _focus.addListener(_left);
    _resumes = AppLifecycleListener(onResume: () => unawaited(_read()));
    unawaited(_readName());
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final shut = LockShut.of(context);
    if (shut == _shut && _asked > 0) return;
    _shut = shut;
    if (shut) {
      _asked++;
      _held.clear();
      _talk = null;
      _older = null;
      _unread = null;
    } else {
      unawaited(_read());
    }
  }

  @override
  void dispose() {
    _resumes.dispose();
    _focus.dispose();
    super.dispose();
  }

  /// A box left with nothing written is the one line again.
  void _left() {
    if (!_focus.hasFocus && widget.draft.words.text.isEmpty) {
      setState(() => _composing = false);
    }
  }

  Future<void> _readName() async {
    final name = await widget.messages.myName();
    if (mounted) setState(() => _me = name);
  }

  Future<void> _read() async {
    if (_shut) return;
    final asked = ++_asked;
    try {
      final talk = await widget.messages.talk(widget.org, widget.other);
      if (!mounted || asked != _asked) return;
      setState(() {
        // A page that touches nothing held leaves a hole, so what is
        // older is read again from it.
        if (!talk.messages.any((one) => _held.containsKey(one.id))) {
          _held.clear();
          _older = talk.older;
        }
        for (final one in talk.messages) {
          _held[one.id] = one;
        }
        _talk = talk;
        _unread = null;
        _olderUnread = false;
      });
    } on MessagesUnread catch (unread) {
      if (!mounted || asked != _asked) return;
      setState(() {
        if (unread.gone) {
          _talk = null;
          _held.clear();
        }
        _unread = unread;
      });
    }
  }

  Future<void> _readOlder() async {
    final before = _older;
    if (before == null || _readingOlder) return;
    _readingOlder = true;
    final asked = _asked;
    try {
      final talk = await widget.messages.talk(
        widget.org,
        widget.other,
        older: before,
      );
      if (!mounted || asked != _asked) return;
      setState(() {
        for (final one in talk.messages) {
          _held[one.id] = one;
        }
        _older = talk.older;
        _olderUnread = false;
      });
    } on MessagesUnread {
      if (mounted && asked == _asked) setState(() => _olderUnread = true);
    } finally {
      _readingOlder = false;
    }
  }

  /// A page that did not come is asked for again only by a press.
  bool _near(ScrollNotification scroll) {
    if (!_olderUnread && scroll.metrics.extentAfter < 300) {
      unawaited(_readOlder());
    }
    return false;
  }

  Future<void> _send() async {
    final kept = await widget.draft.send(
      widget.messages,
      widget.org,
      widget.other,
      Words.of(context),
    );
    if (kept == null || !mounted) return;
    setState(() => _held[kept.id] = kept);
    await _read();
  }

  void _compose() {
    setState(() => _composing = true);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _focus.requestFocus();
    });
  }

  String _name(Counterpart other, Words words) =>
      other.deleted ? words.messageLeft : other.name;

  List<DirectMessage> get _newestFirst => _held.values.toList()
    ..sort((a, b) {
      final at = b.at.compareTo(a.at);
      return at != 0 ? at : b.id.compareTo(a.id);
    });

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([widget.draft, widget.draft.words]),
    builder: (context, _) {
      final words = Words.of(context);
      final talk = _talk;
      final messages = _newestFirst;
      final docked =
          talk != null &&
          talk.canSend &&
          (_composing || widget.draft.words.text.isNotEmpty);
      return Scaffold(
        body: SafeArea(
          bottom: false,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _heading(talk, messages.firstOrNull),
              // A box of many large lines takes no more than is left
              // under the head, and scrolls in it.
              Expanded(
                child: LayoutBuilder(
                  builder: (context, left) => Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Expanded(
                        child: talk != null
                            ? RefreshIndicator.adaptive(
                                onRefresh: _read,
                                child: SelectionArea(
                                  child: _list(talk, messages, docked: docked),
                                ),
                              )
                            : switch (_unread) {
                                null => const Center(
                                  child: CircularProgressIndicator.adaptive(),
                                ),
                                MessagesUnread(gone: true) => Center(
                                  child: Notice(words.messageGone),
                                ),
                                _ => _retry(_read),
                              },
                      ),
                      if (docked)
                        ConstrainedBox(
                          constraints: BoxConstraints(
                            maxHeight: left.maxHeight,
                          ),
                          child: _dock(talk, boxHeight: left.maxHeight / 2),
                        ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      );
    },
  );

  Widget _retry(Future<void> Function() read) {
    final words = Words.of(context);
    return Center(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Notice(words.messageUnread),
          TextButton(
            onPressed: () => unawaited(read()),
            child: Text(words.retry),
          ),
        ],
      ),
    );
  }

  Widget _heading(Talk? talk, DirectMessage? newest) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final other = talk?.other;
    return Container(
      constraints: const BoxConstraints(minHeight: MessageMeasures.head),
      padding: const EdgeInsets.symmetric(horizontal: MessageMeasures.headSide),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: palette.border)),
      ),
      child: Row(
        children: [
          const BackArrow(),
          if (other != null) ...[
            MessageFace(
              bot: other.bot,
              name: _name(other, words),
              look: other.look,
              size: MessageMeasures.headFace,
            ),
            const SizedBox(width: MessageMeasures.headGap),
            Expanded(
              child: MergeSemantics(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      crossAxisAlignment: CrossAxisAlignment.baseline,
                      textBaseline: TextBaseline.alphabetic,
                      children: [
                        Flexible(
                          child: Semantics(
                            header: true,
                            child: Text(
                              _name(other, words),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: MessageMeasures.title.style(
                                palette.foreground,
                              ),
                            ),
                          ),
                        ),
                        if (newest != null) ...[
                          const SizedBox(width: MessageMeasures.timeGap),
                          Text(
                            messageTime(newest.at, widget.now(), words),
                            style: MessageMeasures.time.style(muted),
                          ),
                        ],
                      ],
                    ),
                    Row(
                      spacing: NewTaskMeasures.chipInner,
                      children: [
                        OrgMark(widget.orgName, size: NewTaskMeasures.orgMark),
                        Flexible(
                          child: Text(
                            widget.orgName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: MessageMeasures.time.style(muted),
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }

  /// Drawn from the foot up, so that the newest is in sight and an
  /// older page does not move it; a short one still starts at the top.
  Widget _list(
    Talk talk,
    List<DirectMessage> messages, {
    required bool docked,
  }) {
    final rows = <Widget>[
      if (!docked) _foot(talk),
      if (_unread != null) _retry(_read),
      for (final one in messages) _said(talk.other, one),
      if (_olderUnread)
        _retry(_readOlder)
      else if (_older != null)
        const Center(child: CircularProgressIndicator.adaptive()),
    ];
    return NotificationListener<ScrollNotification>(
      onNotification: _near,
      child: Align(
        alignment: Alignment.topCenter,
        child: ListView.builder(
          reverse: true,
          shrinkWrap: true,
          physics: const AlwaysScrollableScrollPhysics(),
          keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
          padding: const EdgeInsets.fromLTRB(
            MessageMeasures.listSide,
            MessageMeasures.listTop,
            MessageMeasures.listSide,
            MessageMeasures.listBottom,
          ),
          itemCount: rows.length,
          itemBuilder: (context, at) => rows[at],
        ),
      ),
    );
  }

  Widget _said(Counterpart other, DirectMessage one) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final mine = one.from != other.id;
    final name = mine ? _me ?? words.cardMe : _name(other, words);
    return Padding(
      key: ValueKey(one.id),
      padding: const EdgeInsets.only(bottom: MessageMeasures.said),
      child: MergeSemantics(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            MessageFace(
              bot: !mine && other.bot,
              name: name,
              look: mine ? null : other.look,
              size: MessageMeasures.saidFace,
            ),
            const SizedBox(width: MessageMeasures.saidGap),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.baseline,
                    textBaseline: TextBaseline.alphabetic,
                    children: [
                      Expanded(
                        child: Text(
                          name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: MessageMeasures.name.style(palette.foreground),
                        ),
                      ),
                      const SizedBox(width: MessageMeasures.timeGap),
                      Text(
                        messageTime(one.at, widget.now(), words),
                        style: MessageMeasures.saidTime.style(
                          palette.mutedForeground,
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: MessageMeasures.bodyTop),
                  Text(
                    one.body,
                    style: MessageMeasures.body.style(palette.foreground),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// The box a reply is begun in, or why there is none.
  Widget _foot(Talk talk) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = MessageMeasures.person.style(palette.mutedForeground);
    if (!talk.canSend) {
      final why = talk.other.bot && !talk.other.deleted
          ? words.messageCannotReplyBot
          : words.messageCannotReply;
      return Text(why, style: muted);
    }
    final radius = BorderRadius.circular(MessageMeasures.boxRadius);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Semantics(
          button: true,
          child: InkWell(
            borderRadius: radius,
            onTap: _compose,
            child: Container(
              constraints: const BoxConstraints(minHeight: MessageMeasures.box),
              alignment: Alignment.centerLeft,
              padding: const EdgeInsets.symmetric(
                horizontal: MessageMeasures.boxSide,
              ),
              decoration: BoxDecoration(
                border: Border.all(color: palette.input),
                borderRadius: radius,
              ),
              child: Text(
                words.messageReplyTo(_name(talk.other, words)),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: muted,
              ),
            ),
          ),
        ),
        _problem(),
      ],
    );
  }

  Widget _problem() {
    final problem = widget.draft.problem;
    if (problem == null) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.only(top: MessageMeasures.problemTop),
      child: Semantics(
        liveRegion: true,
        child: Text(
          problem,
          style: MessageMeasures.time.style(paletteOf(context).danger),
        ),
      ),
    );
  }

  /// The box grows to [boxHeight] and scrolls in it past that.
  Widget _dock(Talk talk, {required double boxHeight}) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final draft = widget.draft;
    return Container(
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: palette.border)),
      ),
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(
            MessageMeasures.dockSide,
            MessageMeasures.dockTop,
            MessageMeasures.dockSide,
            MessageMeasures.dockBottom,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Flexible(
                child: Container(
                  constraints: BoxConstraints(maxHeight: boxHeight),
                  padding: const EdgeInsets.all(MessageMeasures.dockPad),
                  decoration: BoxDecoration(
                    border: Border.all(color: palette.input),
                    borderRadius: BorderRadius.circular(
                      MessageMeasures.dockRadius,
                    ),
                  ),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: [
                      Expanded(
                        child: TextField(
                          controller: draft.words,
                          focusNode: _focus,
                          readOnly: draft.sending,
                          minLines: 1,
                          maxLines: MessageMeasures.dockLines,
                          keyboardType: TextInputType.multiline,
                          style: MessageMeasures.body.style(palette.foreground),
                          decoration: InputDecoration(
                            hintText: words.messageReplyTo(
                              _name(talk.other, words),
                            ),
                            hintStyle: MessageMeasures.body.style(
                              palette.mutedForeground,
                            ),
                            border: InputBorder.none,
                            isCollapsed: true,
                            contentPadding: MessageMeasures.dockText,
                          ),
                        ),
                      ),
                      IconButton.filled(
                        tooltip: words.messageSend,
                        onPressed: draft.ready
                            ? () => unawaited(_send())
                            : null,
                        style: IconButton.styleFrom(
                          backgroundColor: palette.primary,
                          disabledBackgroundColor: palette.muted,
                          fixedSize: const Size.square(MessageMeasures.send),
                          padding: EdgeInsets.zero,
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(
                              MessageMeasures.sendRadius,
                            ),
                          ),
                        ),
                        icon: Line(
                          LineIcon.arrowUp,
                          size: MessageMeasures.sendIcon,
                          color: draft.ready
                              ? palette.primaryForeground
                              : palette.mutedForeground,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              _problem(),
            ],
          ),
        ),
      ),
    );
  }
}
