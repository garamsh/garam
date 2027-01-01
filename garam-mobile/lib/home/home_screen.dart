import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../chat/chat_row.dart';
import '../devices/list_differs.dart';
import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/screen_header.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import '../tasks/tasks_port.dart';
import 'entry_card.dart';
import 'entry_row.dart';

/// What waits for the owner: what their PCs hold and the tasks that
/// are theirs (ADR-0496).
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
    this.tasks = const [],
    this.tasksUnread = false,
    this.onOpenTasks,
    this.onOpenTask,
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

  /// The tasks in the person's turn; null until they are read.
  final List<TaskSummary>? tasks;
  final bool tasksUnread;

  /// Null where this build has no tasks.
  final VoidCallback? onOpenTasks;

  /// Opens a task that [TaskSummary.asks].
  final ValueChanged<TaskSummary>? onOpenTask;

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
          action: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (onOpenTasks != null)
                _headerButton(
                  context,
                  LineIcon.tasks,
                  words.tasksTitle,
                  onOpenTasks!,
                ),
              _headerButton(
                context,
                LineIcon.settings,
                words.settings,
                onOpenSettings,
              ),
            ],
          ),
        ),
        Expanded(
          child: switch (home) {
            null => const SizedBox.shrink(),
            // The tasks are garam's and need no PC.
            NoHomeHost() when _noTasks => Notice(words.noHost),
            OtherListHome() when _noTasks => Align(
              alignment: Alignment.topCenter,
              child: ListDiffers(onRelink: onLink),
            ),
            NoHomeHost() => _list(context, [
              ..._turn(context, const []),
              () => _Aside(words.noHost),
            ]),
            OtherListHome() => _list(context, [
              ..._turn(context, const []),
              () => ListDiffers(onRelink: onLink),
            ]),
            HostHome() => _list(context, _hostRows(context, home)),
          },
        ),
      ],
    );
  }

  bool get _noTasks => (tasks?.isEmpty ?? true) && !tasksUnread;

  Widget _headerButton(
    BuildContext context,
    LineIcon icon,
    String tooltip,
    VoidCallback onPressed,
  ) => IconButton(
    onPressed: onPressed,
    tooltip: tooltip,
    icon: Line(
      icon,
      size: HeaderMeasures.icon,
      color: paletteOf(context).mutedForeground,
    ),
  );

  List<Widget Function()> _hostRows(BuildContext context, HostHome home) {
    final words = Words.of(context);
    final on = home.pcs.where((pc) => pc.on);
    final off = home.pcs.where((pc) => !pc.on);
    return [
      if (home.missing.isNotEmpty)
        () => _Aside(words.missingSources(home.missing.join(', '))),
      for (final name in home.lost) () => _Lost(name),
      ..._turn(context, [
        for (final pc in on)
          for (final entry in pc.entries) (pc, entry),
      ]),
      for (final pc in off)
        if (pc.entries.isNotEmpty) ...[
          () => _Offline(pc),
          for (final entry in pc.entries) () => _entry(pc, entry),
        ],
      if (home.waiting == 0 && (tasks?.isEmpty ?? false) && !tasksUnread)
        () => const _NothingWaits(),
    ];
  }

  /// What waits on the PCs that are on, with each task before the first
  /// of them that is older.
  List<Widget Function()> _turn(
    BuildContext context,
    List<(PcView, Entry)> entries,
  ) {
    final mine = [...?tasks]..sort((a, b) => b.at.compareTo(a.at));
    var next = 0;
    final rows = <Widget Function()>[
      if (tasksUnread) () => _Aside(Words.of(context).missingSources('garam')),
    ];
    for (final (pc, entry) in entries) {
      while (next < mine.length && mine[next].at.isAfter(entry.at)) {
        rows.add(_task(context, mine[next++]));
      }
      rows.add(() => _entry(pc, entry));
    }
    while (next < mine.length) {
      rows.add(_task(context, mine[next++]));
    }
    return rows;
  }

  Widget Function() _task(BuildContext context, TaskSummary task) => () {
    final words = Words.of(context);
    return HomeRow(
      key: ValueKey((task.org, task.id)),
      face: switch (task.requester.look) {
        final look? => BotAvatar(
          look: look,
          state: null,
          size: HomeMeasures.rowFace,
        ),
        null => InitialAvatar(task.requester.name, size: HomeMeasures.rowFace),
      },
      title: task.title,
      from: task.requester.name,
      space: Organization(task.orgName),
      time: chatTime(task.at, now(), words),
      // A begun one says only where it stands (ADR-0496).
      kind: switch (task.stage) {
        TaskStage.doing => words.stageDoing,
        TaskStage.waiting => words.stageWaiting,
        _ => words.newTask,
      },
      onOpen: task.asks && onOpenTask != null ? () => onOpenTask!(task) : null,
    );
  };

  /// One builder per row, so only what is in sight is drawn.
  Widget _list(BuildContext context, List<Widget Function()> rows) {
    final ios = Theme.of(context).platform == TargetPlatform.iOS;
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
