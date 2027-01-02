import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:intl/intl.dart';

import '../api/gaps.dart';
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
import '../inbox/inbox_port.dart';
import '../inbox/inbox_sections.dart';
import '../inbox/line_actions.dart';
import '../l10n/app_localizations.dart';
import '../tasks/org_filter.dart';
import '../tasks/tasks_port.dart';
import 'entry_card.dart';
import 'entry_row.dart';
import 'inbox_line_row.dart';
import 'line_sheet.dart';

/// How many wait for the person, or null where that is not known.
int? homeCount(Home? home, InboxList? inbox, List<TaskSummary>? tasks) {
  final onPcs = switch (home) {
    null => null,
    HostHome(:final waiting) => waiting,
    _ => 0,
  };
  return onPcs == null ? null : turnCount(onPcs, inbox, tasks ?? const []);
}

/// What waits for the owner: what their PCs hold, the tasks that are
/// theirs and the Inbox's rows (ADR-0496), and under them what else
/// came.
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
    this.linkPrompt,
    required this.onOpenSettings,
    this.tasks = const [],
    this.tasksUnread = false,
    this.onOpenTasks,
    this.onWrite,
    this.onOpenTask,
    this.taskGaps = const Gaps(),
    this.inbox = const InboxList(),
    this.inboxUnread = false,
    this.onOpenLine,
    this.onMoreNews,
    this.orgs = const [],
    this.org,
    this.onChooseOrg,
    this.lineActions,
    this.onLineAction,
    this.onHoldLine,
    this.problem,
    this.seatsUnread,
  });

  /// The organizations one of which can be looked at alone.
  final List<TaskOrg> orgs;

  /// The one looked at, null for all. [inbox] and [tasks] are then its
  /// own, and what is on the PCs is left out.
  final TaskOrg? org;
  final VoidCallback? onChooseOrg;

  /// What holding a line offers, none where it cannot be held.
  final List<LineAction> Function(InboxLine line)? lineActions;
  final void Function(InboxLine line, LineAction action)? onLineAction;
  final void Function(InboxLine line, List<LineAction> actions)? onHoldLine;

  /// What is said where the last thing asked of a line did not go.
  final String? problem;

  /// What is said where seats were not read.
  final String? seatsUnread;

  /// Null until the port has answered.
  final Home? home;
  final HostPort host;
  final DateTime Function() now;
  final ScrollController scroll;
  final void Function(String chatId) onOpenChat;
  final void Function(String cardId) onOpenSend;

  /// Null where this build links no PC.
  final VoidCallback? onLink;

  /// The way to link a PC, shown where there is none. Null where this
  /// build links no PC, which is then only said.
  final Widget? linkPrompt;
  final VoidCallback onOpenSettings;

  /// The tasks in the person's turn; null until they are read.
  final List<TaskSummary>? tasks;
  final bool tasksUnread;

  /// Null where this build has no tasks.
  final VoidCallback? onOpenTasks;

  /// Opens a new message; null where this garam has none.
  final VoidCallback? onWrite;

  /// Opens a task that [TaskSummary.asks].
  final ValueChanged<TaskSummary>? onOpenTask;
  final Gaps taskGaps;

  /// Null until it is read.
  final InboxList? inbox;
  final bool inboxUnread;

  /// What opens a line, or null where nothing on the phone does.
  final VoidCallback? Function(InboxLine line)? onOpenLine;

  /// Reads the next page of the Inbox.
  final VoidCallback? onMoreNews;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final home = this.home;
    final waiting = org == null
        ? homeCount(home, inbox, tasks) ?? 0
        : turnCount(0, inbox, tasks ?? const []);
    final sections = sectionsOf(
      inbox?.rows ?? const [],
      tasks ?? const [],
      now(),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ScreenHeader(
          words.titleYourTurn,
          count: waiting > 0 ? waiting : null,
          action: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (onWrite != null)
                _headerButton(
                  context,
                  LineIcon.write,
                  words.messageNew,
                  onWrite!,
                ),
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
        if (orgs.length > 1 && onChooseOrg != null)
          OrgChip(org, onPressed: onChooseOrg!),
        if (problem case final problem?)
          Semantics(liveRegion: true, child: _Aside(problem)),
        if (seatsUnread case final unread?) _Aside(unread),
        Expanded(
          child: switch (home) {
            _ when org != null => _list(context, [
              ..._turn(context, sections, const []),
              if (_allDone(sections)) () => const _NothingWaits(),
              ..._news(context, sections),
            ]),
            null => const SizedBox.shrink(),
            // The tasks and the Inbox are garam's and need no PC.
            NoHomeHost() when _nothing(sections) => switch (linkPrompt) {
              final prompt? => Center(
                child: SingleChildScrollView(child: prompt),
              ),
              null => Notice(words.noHost),
            },
            OtherListHome() when _nothing(sections) => Align(
              alignment: Alignment.topCenter,
              child: ListDiffers(onRelink: onLink),
            ),
            NoHomeHost() => _list(context, [
              ..._turn(context, sections, const []),
              () => linkPrompt ?? _Aside(words.noHost),
              ..._news(context, sections),
            ]),
            OtherListHome() => _list(context, [
              ..._turn(context, sections, const []),
              () => ListDiffers(onRelink: onLink),
              ..._news(context, sections),
            ]),
            HostHome() => _list(context, _hostRows(context, sections, home)),
          },
        ),
      ],
    );
  }

  bool get _unread => tasksUnread || inboxUnread;

  Gaps get _gaps {
    final other = inbox?.gaps ?? const Gaps();
    return Gaps(
      absent: taskGaps.absent || other.absent,
      notYet: {...taskGaps.notYet, ...other.notYet}.toList(),
      slow: {...taskGaps.slow, ...other.slow}.toList(),
      moving: {...taskGaps.moving, ...other.moving}.toList(),
      allMoving: taskGaps.allMoving || other.allMoving,
    );
  }

  /// Whether all that could be read holds nothing that waits.
  bool _allDone(Sections sections) =>
      tasks != null &&
      inbox != null &&
      sections.yours.isEmpty &&
      sections.tasks.isEmpty &&
      !_unread;

  bool get _mailUnread => inbox?.mailUnread ?? false;

  bool _nothing(Sections sections) =>
      sections.yours.isEmpty &&
      sections.tasks.isEmpty &&
      sections.news.isEmpty &&
      _gaps.none &&
      !_mailUnread &&
      !(inbox?.more ?? false) &&
      !_unread;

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

  List<Widget Function()> _hostRows(
    BuildContext context,
    Sections sections,
    HostHome home,
  ) {
    final words = Words.of(context);
    final on = home.pcs.where((pc) => pc.on);
    final off = home.pcs.where((pc) => !pc.on);
    return [
      if (home.missing.isNotEmpty)
        () => _Aside(words.missingSources(home.missing.join(', '))),
      for (final name in home.lost) () => _Lost(name),
      ..._turn(context, sections, [
        for (final pc in on)
          for (final entry in pc.entries) (pc, entry),
      ]),
      for (final pc in off)
        if (pc.entries.isNotEmpty) ...[
          () => _Offline(pc),
          for (final entry in pc.entries) () => _entry(pc, entry),
        ],
      if (home.waiting == 0 && _allDone(sections)) () => const _NothingWaits(),
      ..._news(context, sections),
    ];
  }

  /// What else came, and what of garam could not be shown. The count is
  /// said only where every page was read.
  List<Widget Function()> _news(BuildContext context, Sections sections) {
    final words = Words.of(context);
    final gaps = _gaps;
    final more = inbox?.more ?? false;
    return [
      if (sections.news.isNotEmpty || !gaps.none || _mailUnread)
        () => _Section(
          words.news,
          count: more || sections.news.isEmpty ? null : sections.news.length,
        ),
      if (gaps.absent) () => _Aside(words.notHereYet),
      if (gaps.notYet.isNotEmpty)
        () => _Aside(words.notHereNames(gaps.notYet.join(', '))),
      if (gaps.slow.isNotEmpty)
        () => _Aside(words.slowSources(gaps.slow.join(', '))),
      if (gaps.moving.isNotEmpty)
        () => _Aside(words.tasksMovingOrgs(gaps.moving.join(', '))),
      if (gaps.allMoving) () => _Aside(words.tasksMovingAll),
      if (_mailUnread) () => _Aside(words.orgMailUnread),
      for (final line in sections.news) () => _line(context, line),
      if (more) () => _More(key: ValueKey(inbox!.pages), onMore: onMoreNews),
    ];
  }

  Widget _line(BuildContext context, InboxLine line) {
    final actions = line.head.what == InboxWhat.unknown
        ? const <LineAction>[]
        : lineActions?.call(line) ?? const <LineAction>[];
    final words = Words.of(context);
    return InboxLineRow(
      line,
      key: ValueKey(line.key),
      now: now,
      onOpen: onOpenLine?.call(line),
      onHold: actions.isEmpty ? null : () => onHoldLine?.call(line, actions),
      actions: {
        for (final action in actions)
          CustomSemanticsAction(label: actionLabel(action, words)): () =>
              onLineAction?.call(line, action),
      },
    );
  }

  /// What waits on the PCs that are on, with each thing of garam's that
  /// waits before the first of them that is older.
  List<Widget Function()> _turn(
    BuildContext context,
    Sections sections,
    List<(PcView, Entry)> entries,
  ) {
    final mine = <(DateTime, Widget Function())>[
      for (final line in sections.yours) (line.at, () => _line(context, line)),
      for (final task in sections.tasks) (task.at, _task(context, task)),
    ]..sort((a, b) => b.$1.compareTo(a.$1));
    var next = 0;
    final rows = <Widget Function()>[
      if (_unread) () => _Aside(Words.of(context).missingSources('garam')),
    ];
    for (final (pc, entry) in entries) {
      while (next < mine.length && mine[next].$1.isAfter(entry.at)) {
        rows.add(mine[next++].$2);
      }
      rows.add(() => _entry(pc, entry));
    }
    while (next < mine.length) {
      rows.add(mine[next++].$2);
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
      onOpen: onOpenTask != null ? () => onOpenTask!(task) : null,
    );
  };

  /// One builder per row, so only what is in sight is drawn.
  Widget _list(BuildContext context, List<Widget Function()> rows) {
    final ios = Theme.of(context).platform == TargetPlatform.iOS;
    return ListView.builder(
      controller: scroll,
      padding: EdgeInsets.only(
        // Clear of a menu that floats over the list.
        bottom:
            MediaQuery.paddingOf(context).bottom +
            (ios ? HomeMeasures.listBottomIos : HomeMeasures.listBottomAndroid),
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

class _Section extends StatelessWidget {
  const _Section(this.title, {required this.count});

  final String title;

  /// Null where it is not known.
  final int? count;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Semantics(
      container: true,
      header: true,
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
                style: HomeMeasures.sectionCount.style(palette.mutedForeground),
              ),
          ],
        ),
      ),
    );
  }
}

/// Asks for the next page once it is near enough to be built.
class _More extends StatefulWidget {
  const _More({super.key, required this.onMore});

  final VoidCallback? onMore;

  @override
  State<_More> createState() => _MoreState();
}

class _MoreState extends State<_More> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => widget.onMore?.call());
  }

  @override
  Widget build(BuildContext context) => const SizedBox(height: 1);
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
