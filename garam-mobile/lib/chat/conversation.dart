import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'owner_words.dart';
import 'reply.dart';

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
  });

  final Chat chat;
  final DateTime Function() now;
  final void Function(String wordsId) onTakeBack;
  final void Function(String wordsId) onSendAgain;

  @override
  State<Conversation> createState() => _ConversationState();
}

class _ConversationState extends State<Conversation> {
  final _scroll = ScrollController();
  final _centre = UniqueKey();
  late final int _opened = _settled(widget.chat.entries);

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
    final wrote =
        entries.length > old.chat.entries.length &&
        entries.skip(old.chat.entries.length).any((e) => e is OwnerWords);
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

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final entries = widget.chat.entries;
    final above = _opened.clamp(0, entries.length);
    Widget item(ChatEntry entry) => Padding(
      key: ValueKey(entry.id),
      padding: const EdgeInsets.symmetric(
        horizontal: ConversationMeasures.side,
      ),
      child: switch (entry) {
        OwnerWords() => OwnerWordsView(
          entry,
          onTakeBack: () => widget.onTakeBack(entry.id),
          onSendAgain: () => widget.onSendAgain(entry.id),
        ),
        StaysOnHost() => Padding(
          padding: const EdgeInsets.only(bottom: ConversationMeasures.gap),
          child: ConstrainedBox(
            constraints: const BoxConstraints(
              minHeight: ConversationMeasures.keptLine,
            ),
            child: Center(
              child: Text(
                Words.of(context).staysOnHost,
                textAlign: TextAlign.center,
                style: ConversationMeasures.time.style(
                  paletteOf(context).mutedForeground,
                ),
              ),
            ),
          ),
        ),
        BotReply() => ReplyView(
          entry,
          botName: widget.chat.botName,
          now: widget.now,
        ),
      },
    );
    return CustomScrollView(
      controller: _scroll,
      center: _centre,
      anchor: 1,
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      slivers: [
        SliverPadding(
          padding: const EdgeInsets.only(top: ConversationMeasures.gap),
          sliver: SliverList.builder(
            itemCount: above,
            itemBuilder: (_, i) => item(entries[above - 1 - i]),
          ),
        ),
        SliverList.builder(
          key: _centre,
          itemCount: entries.length - above,
          itemBuilder: (_, i) => item(entries[above + i]),
        ),
      ],
    );
  }
}
