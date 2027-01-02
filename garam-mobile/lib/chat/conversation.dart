import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import 'card_line.dart';
import '../l10n/app_localizations.dart';
import 'more_row.dart';
import 'owner_words.dart';
import 'raised.dart';
import 'reply.dart';
import 'send_line.dart';
import 'work_line.dart';

/// What was said, the latest at the bottom. What was there when the chat
/// opened lies above the centre of the scroll and what came after below
/// it, so a growing reply never moves what is being read.
class Conversation extends StatefulWidget {
  const Conversation({
    super.key,
    required this.chat,
    required this.now,
    required this.onTakeBack,
    required this.onSendAgain,
    required this.onEdit,
    required this.onOlder,
    required this.onRest,
    required this.onSteps,
    required this.onAllow,
    this.onCard,
    this.onStop,
  });

  final Chat chat;
  final DateTime Function() now;
  final void Function(String wordsId) onTakeBack;
  final void Function(String wordsId) onSendAgain;
  final void Function(OwnerWords words) onEdit;

  /// Stops the work of a line; null where none can be stopped from
  /// here.
  final void Function(String workId)? onStop;
  final VoidCallback onOlder;
  final void Function(String entryId) onRest;
  final void Function(String workId) onSteps;

  /// Leads to where a waiting send is allowed, null where this phone
  /// cannot allow it.
  final VoidCallback? onAllow;

  /// Opens a bot's card, null where this build reads none.
  final void Function(CardLine card)? onCard;

  @override
  State<Conversation> createState() => _ConversationState();
}

class _ConversationState extends State<Conversation> {
  final _scroll = ScrollController();
  final _centre = UniqueKey();
  late int _opened = _settled(widget.chat.entries);

  /// A reply still being written goes below the centre.
  static int _settled(List<ChatEntry> entries) {
    final writing = entries.indexWhere((e) => e is BotReply && e.writing);
    return writing < 0 ? entries.length : writing;
  }

  @override
  void initState() {
    super.initState();
    if (_opened < widget.chat.entries.length) _follow();
  }

  @override
  void didUpdateWidget(Conversation old) {
    super.didUpdateWidget(old);
    final entries = widget.chat.entries;
    // Older entries go above what is held, and move nothing on screen.
    final first = old.chat.entries.firstOrNull?.id;
    final shift = first == null
        ? 0
        : entries.indexWhere((entry) => entry.id == first);
    if (shift > 0) _opened += shift;
    final wrote =
        entries.length > old.chat.entries.length &&
        entries
            .skip(old.chat.entries.length + (shift > 0 ? shift : 0))
            .any((e) => e is OwnerWords);
    if (wrote || _readingTheEnd) _follow();
  }

  /// Asked before the change is laid out. A finger on the list wins.
  bool get _readingTheEnd =>
      _scroll.hasClients &&
      !_scroll.position.isScrollingNotifier.value &&
      _scroll.position.maxScrollExtent - _scroll.offset <
          ConversationMeasures.followWithin;

  void _follow() => WidgetsBinding.instance.addPostFrameCallback((_) {
    if (_scroll.hasClients) _scroll.jumpTo(_scroll.position.maxScrollExtent);
  });

  /// Whether [entry] is a line under words, pressed a little below what
  /// it shows.
  static bool _isLine(ChatEntry? entry) =>
      entry is WorkLine || entry is SendLine;

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final entries = widget.chat.entries;
    final above = _opened.clamp(0, entries.length);
    Widget whole(ChatEntry entry, More rest, Widget said) => rest == More.none
        ? said
        : Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              said,
              MoreRow(
                rest,
                label: Words.of(context).showRest,
                onRead: () => widget.onRest(entry.id),
              ),
            ],
          );
    Widget padded(ChatEntry? previous, ChatEntry entry, ChatEntry? next) =>
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: ConversationMeasures.side,
          ),
          child: switch (entry) {
            OwnerWords() => whole(
              entry,
              entry.rest,
              OwnerWordsView(
                entry,
                gapBelow: !_isLine(next),
                onTakeBack: () => widget.onTakeBack(entry.id),
                onSendAgain: () => widget.onSendAgain(entry.id),
                onEdit: () => widget.onEdit(entry),
              ),
            ),
            StaysOnHost() || AutomationBegan() => Padding(
              padding: const EdgeInsets.only(bottom: ConversationMeasures.gap),
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  minHeight: ConversationMeasures.keptLine,
                ),
                child: Center(
                  child: Text(
                    entry is AutomationBegan
                        ? Words.of(context).automationBegan
                        : Words.of(context).staysOnHost,
                    textAlign: TextAlign.center,
                    style: ConversationMeasures.time.style(
                      paletteOf(context).mutedForeground,
                    ),
                  ),
                ),
              ),
            ),
            WorkLine() => Padding(
              // Words of the owner, or the end, stand as far from it as
              // from a reply.
              padding: EdgeInsets.only(
                bottom: next == null || next is OwnerWords
                    ? ConversationMeasures.gap - WorkMeasures.reachBelow
                    : 0,
              ),
              child: WorkLineView(
                entry,
                now: widget.now,
                onStop: switch ((widget.onStop, entry.state)) {
                  (final stop?, WorkState.running || WorkState.waiting) =>
                    () => stop(entry.work),
                  _ => null,
                },
                onOpen: widget.chat.pcOn && entry.steps > 0
                    ? () => widget.onSteps(entry.work)
                    : null,
              ),
            ),
            CardLine() => CardLineView(
              entry,
              onOpen: switch (widget.onCard) {
                final open? => () => open(entry),
                null => null,
              },
            ),
            SendLine() => SendLineView(
              pc: widget.chat.pc,
              onOpen: widget.onAllow,
              // Where it is pressed to allow, it leaves the line of a
              // work above all of its reach.
              lift: previous is WorkLine && widget.onAllow != null
                  ? WorkMeasures.reachBelow
                  : 0,
              gapAbove: switch (previous) {
                // A reply and the line of a work hold their own room.
                WorkLine() when widget.onAllow == null =>
                  SendLineMeasures.namedTop,
                WorkLine() || BotReply() => 0,
                _ => ConversationMeasures.gap,
              },
            ),
            BotReply() => whole(
              entry,
              entry.rest,
              ReplyView(entry, botName: widget.chat.botName, now: widget.now),
            ),
          },
        );
    Widget item(int index) {
      final entry = entries[index];
      final previous = index == 0 ? null : entries[index - 1];
      final said = padded(previous, entry, entries.elementAtOrNull(index + 1));
      return KeyedSubtree(
        key: ValueKey(entry.id),
        child: previous is WorkLine && (entry is BotReply || entry is SendLine)
            ? Raised(by: WorkMeasures.reachBelow, child: said)
            : said,
      );
    }

    final older = widget.chat.pcOn ? widget.chat.older : More.none;
    final scroll = CustomScrollView(
      controller: _scroll,
      center: _centre,
      anchor: 1,
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      slivers: [
        if (older != More.none)
          SliverToBoxAdapter(
            child: MoreRow(
              older,
              label: Words.of(context).olderChat,
              onRead: widget.onOlder,
            ),
          ),
        SliverPadding(
          padding: const EdgeInsets.only(top: ConversationMeasures.gap),
          sliver: SliverList.builder(
            itemCount: above,
            itemBuilder: (_, i) => item(above - 1 - i),
          ),
        ),
        SliverList.builder(
          key: _centre,
          itemCount: entries.length - above,
          itemBuilder: (_, i) => item(above + i),
        ),
      ],
    );
    return NotificationListener<ScrollUpdateNotification>(
      onNotification: (scrolled) {
        // Read as the top is near. One that failed waits for a press.
        if (older == More.there &&
            scrolled.metrics.extentBefore < ConversationMeasures.olderWithin) {
          widget.onOlder();
        }
        return false;
      },
      child: scroll,
    );
  }
}
