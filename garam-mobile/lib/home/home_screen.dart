import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/screen_header.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'entry_card.dart';
import 'entry_row.dart';
import 'work_row.dart';

/// What waits for the owner, then what the bots are doing.
class HomeScreen extends StatelessWidget {
  const HomeScreen({
    super.key,
    required this.home,
    required this.host,
    required this.now,
    required this.scroll,
    required this.onOpenChat,
    required this.onOpenSend,
    this.onLink,
    required this.onOpenSettings,
    this.onOpenTasks,
  });

  /// Null until the port has answered.
  final Home? home;
  final HostPort host;
  final DateTime Function() now;
  final ScrollController scroll;
  final void Function(String chatId) onOpenChat;
  final void Function(String cardId) onOpenSend;

  /// Null where this build links no PC.
  final VoidCallback? onLink;
  final VoidCallback onOpenSettings;

  /// Null where this build has no tasks.
  final VoidCallback? onOpenTasks;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final home = this.home;
    final waiting = home is HostHome ? home.waiting ?? 0 : 0;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ScreenHeader(
          words.titleYourTurn,
          count: waiting > 0 ? waiting : null,
          action: IconButton(
            onPressed: onOpenSettings,
            tooltip: words.settings,
            icon: Line(
              LineIcon.settings,
              size: HeaderMeasures.icon,
              color: paletteOf(context).mutedForeground,
            ),
          ),
        ),
        Expanded(
          child: switch (home) {
            null => const SizedBox.shrink(),
            NoHomeHost() => Notice(words.noHost),
            OtherListHome() => _OtherList(onLink),
            HostHome() => _list(context, home),
          },
        ),
      ],
    );
  }

  /// One builder per row, so only what is in sight is drawn.
  Widget _list(BuildContext context, HostHome home) {
    final words = Words.of(context);
    final ios = Theme.of(context).platform == TargetPlatform.iOS;
    final on = home.pcs.where((pc) => pc.on);
    final off = home.pcs.where((pc) => !pc.on).toList();
    final working = on.fold<int>(0, (sum, pc) => sum + pc.worksTotal);
    final rows = <Widget Function()>[
      if (home.missing.isNotEmpty)
        () => _Aside(words.missingSources(home.missing.join(', '))),
      for (final name in home.lost) () => _Lost(name),
      for (final pc in on)
        for (final entry in pc.entries) () => _entry(pc, entry),
      for (final pc in off)
        if (pc.entries.isNotEmpty) ...[
          () => _Offline(pc),
          for (final entry in pc.entries) () => _entry(pc, entry),
        ],
      if (home.waiting == 0) () => const _NothingWaits(),
      // The way to the tasks, whether or not a bot works now.
      if (working > 0 || off.isNotEmpty || onOpenTasks != null)
        () => _Section(
          words.working,
          count: off.isEmpty && home.lost.isEmpty ? working : null,
          onOpen: onOpenTasks,
        ),
      for (final pc in on)
        for (final work in pc.works)
          () => WorkRow(
            work,
            key: ValueKey(work.id),
            bot: pc.bots[work.botId],
            now: now,
            onOpen: _opening(work.chatId),
          ),
      for (final pc in off) () => _Aside(words.workUnknown(pc.name)),
    ];
    return ListView.builder(
      controller: scroll,
      padding: EdgeInsets.only(
        bottom: ios
            ? HomeMeasures.listBottomIos
            : HomeMeasures.listBottomAndroid,
      ),
      itemCount: rows.length,
      itemBuilder: (context, index) => rows[index](),
    );
  }

  VoidCallback? _opening(String? chatId) =>
      chatId == null ? null : () => onOpenChat(chatId);

  /// A card for what is decided on it, a row for what is read elsewhere.
  Widget _entry(PcView pc, Entry entry) => switch (entry.kind) {
    EntryKind.send ||
    EntryKind.task ||
    EntryKind.comment ||
    EntryKind.meeting => EntryRow(
      entry,
      key: ValueKey(entry.id),
      pc: pc,
      now: now,
      onOpen: entry.kind == EntryKind.send
          ? (pc.on && entry.here ? () => onOpenSend(entry.id) : null)
          : _opening(entry.chatId),
    ),
    EntryKind.choose || EntryKind.contact || EntryKind.other => EntryCard(
      entry,
      key: ValueKey(entry.id),
      pc: pc,
      host: host,
      now: now,
      onOpenChat: _opening(entry.chatId),
    ),
  };
}

/// The line over what waited on a PC that is off.
class _Offline extends StatelessWidget {
  const _Offline(this.pc);

  final PcView pc;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: HomeMeasures.offlineHeight),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: HomeMeasures.side),
        child: Row(
          children: [
            Line(
              LineIcon.computer,
              size: HomeMeasures.offlineIcon,
              color: muted,
            ),
            const SizedBox(width: HomeMeasures.offlineGap),
            Expanded(
              child: Wrap(
                spacing: HomeMeasures.offlineGap,
                children: [
                  Text(
                    words.pcOff(pc.name),
                    style: HomeMeasures.offlinePc.style(palette.foreground),
                  ),
                  Text(
                    words.asOf(DateFormat.Hm(words.localeName).format(pc.at)),
                    style: HomeMeasures.offline.style(muted),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Pressed, it leads to joining the account's list. Nothing opens by
/// itself on garam's word that there is another (specs/remote-devices
/// §5.8).
class _OtherList extends StatelessWidget {
  const _OtherList(this.onLink);

  final VoidCallback? onLink;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Align(
      alignment: Alignment.topCenter,
      child: InkWell(
        onTap: onLink,
        child: Semantics(
          button: onLink != null,
          child: ConstrainedBox(
            constraints: const BoxConstraints(
              minHeight: HomeMeasures.offlineHeight,
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: HomeMeasures.side,
              ),
              child: Row(
                spacing: HomeMeasures.offlineGap,
                children: [
                  Line(
                    LineIcon.computer,
                    size: HomeMeasures.offlineIcon,
                    color: palette.mutedForeground,
                  ),
                  Expanded(
                    child: Text(
                      Words.of(context).otherList,
                      style: HomeMeasures.offline.style(palette.foreground),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// A PC that the phone has to be added to again, where one that is off is
/// named.
class _Lost extends StatelessWidget {
  const _Lost(this.pc);

  final String pc;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: HomeMeasures.offlineHeight),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: HomeMeasures.side),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Line(
              LineIcon.computer,
              size: HomeMeasures.offlineIcon,
              color: muted,
            ),
            const SizedBox(width: HomeMeasures.offlineGap),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Wrap(
                    spacing: HomeMeasures.offlineGap,
                    children: [
                      Text(
                        words.pcLost,
                        style: HomeMeasures.offlinePc.style(palette.foreground),
                      ),
                      Text(pc, style: HomeMeasures.offline.style(muted)),
                    ],
                  ),
                  Text(
                    words.pcLostHow,
                    style: HomeMeasures.offline.style(muted),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _NothingWaits extends StatelessWidget {
  const _NothingWaits();

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Container(
      constraints: const BoxConstraints(minHeight: HomeMeasures.emptyHeight),
      margin: const EdgeInsets.fromLTRB(
        HomeMeasures.side,
        HomeMeasures.emptyTop,
        HomeMeasures.side,
        HomeMeasures.emptyBottom,
      ),
      padding: const EdgeInsets.symmetric(horizontal: HomeMeasures.emptySide),
      decoration: BoxDecoration(
        color: palette.muted,
        borderRadius: BorderRadius.circular(HomeMeasures.cardRadius),
      ),
      child: Row(
        children: [
          Line(
            LineIcon.check,
            size: HomeMeasures.emptyIcon,
            color: palette.foreground,
          ),
          const SizedBox(width: HomeMeasures.emptyGap),
          Expanded(
            child: Text(
              Words.of(context).nothingWaits,
              style: HomeMeasures.empty.style(palette.foreground),
            ),
          ),
        ],
      ),
    );
  }
}

class _Section extends StatelessWidget {
  const _Section(this.title, {required this.count, required this.onOpen});

  final String title;

  /// Null where it is not known.
  final int? count;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Semantics(
      container: true,
      header: true,
      button: onOpen != null,
      child: InkWell(
        onTap: onOpen,
        child: Container(
          constraints: const BoxConstraints(
            minHeight: HomeMeasures.sectionHeight,
          ),
          margin: EdgeInsets.only(
            top: Theme.of(context).platform == TargetPlatform.iOS
                ? HomeMeasures.sectionTopIos
                : HomeMeasures.sectionTopAndroid,
          ),
          padding: const EdgeInsets.symmetric(horizontal: HomeMeasures.side),
          child: Row(
            spacing: HomeMeasures.sectionGap,
            children: [
              Expanded(
                child: Text(
                  title,
                  style: HomeMeasures.section.style(palette.foreground),
                ),
              ),
              if (count case final count?)
                Text(
                  '$count',
                  style: HomeMeasures.sectionCount.style(
                    palette.mutedForeground,
                  ),
                ),
              if (onOpen != null)
                Line(
                  LineIcon.chevronForward,
                  size: HomeMeasures.sectionChevron,
                  color: palette.mutedForeground,
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// A line saying what is not known.
class _Aside extends StatelessWidget {
  const _Aside(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(
      HomeMeasures.side,
      HomeMeasures.unknownTop,
      HomeMeasures.side,
      0,
    ),
    child: Text(
      text,
      style: HomeMeasures.unknown.style(paletteOf(context).mutedForeground),
    ),
  );
}
