import 'dart:async';

import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../design/back_arrow.dart';
import '../design/bot_avatar.dart';
import '../design/choice_buttons.dart';
import '../design/icons.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/segments.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'org_filter.dart';
import 'task_start.dart';
import 'tasks_port.dart';

/// When a task last changed: the time today, "Yesterday", else the date.
String taskTime(DateTime at, DateTime now, Words words) {
  final day = DateTime(at.year, at.month, at.day);
  if (day == DateTime(now.year, now.month, now.day)) {
    return DateFormat.Hm(words.localeName).format(at);
  }
  if (day == DateTime(now.year, now.month, now.day - 1)) return words.yesterday;
  return DateFormat.MMMd(words.localeName).format(at);
}

/// Every task, the open ones apart from the finished.
class TaskListScreen extends StatefulWidget {
  const TaskListScreen({
    super.key,
    required this.tasks,
    required this.now,
    required this.onOpen,
    required this.onNew,
  });

  /// Makes a task in one of these organizations.
  final ValueChanged<List<TaskOrg>> onNew;

  /// Opens a task.
  final ValueChanged<TaskSummary> onOpen;

  final TasksPort tasks;
  final DateTime Function() now;

  @override
  State<TaskListScreen> createState() => _TaskListScreenState();
}

class _TaskListScreenState extends State<TaskListScreen> {
  late Stream<TaskList> _lists = widget.tasks.watch();

  /// The organization looked at alone, null for all of them.
  TaskOrg? _org;
  TaskList? _list;
  var _done = false;
  var _orgs = const <TaskOrg>[];

  @override
  void initState() {
    super.initState();
    _readOrgs();
  }

  /// With no organization, or none read, there is nowhere to make a task.
  Future<void> _readOrgs() async {
    try {
      final orgs = await widget.tasks.orgs();
      if (mounted) setState(() => _orgs = orgs);
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: StreamBuilder<TaskList>(
          // Nothing of the organization left is shown for the next.
          key: ValueKey(_org?.slug),
          stream: _lists,
          builder: (context, snapshot) {
            final list = _list = snapshot.data ?? _list;
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                _Header(
                  words.tasksTitle,
                  onNew: _orgs.isEmpty
                      ? null
                      // A new one starts in the organization looked at.
                      : () => widget.onNew([
                          ?_org,
                          for (final org in _orgs)
                            if (org.slug != _org?.slug) org,
                        ]),
                ),
                if (_orgs.length > 1)
                  OrgChip(_org, onPressed: () => unawaited(_chooseOrg())),
                if (list != null) ...[
                  Segments(
                    bottom: TaskMeasures.segmentsBottom,
                    top: TaskMeasures.segmentsTop,
                    labels: [
                      words.tasksOpen(list.openCount),
                      words.tasksDone(list.doneCount),
                    ],
                    chosen: _done ? 1 : 0,
                    onChoose: _choose,
                  ),
                  if (snapshot.hasError) _Line(words.tasksUnreadList),
                  if (list.gaps.absent) _Line(words.notHereYet),
                  if (list.gaps.notYet.isNotEmpty)
                    _Line(words.notHereNames(list.gaps.notYet.join(', '))),
                  if (list.gaps.slow.isNotEmpty)
                    _Line(words.slowSources(list.gaps.slow.join(', '))),
                  if (list.gaps.moving.isNotEmpty)
                    _Line(words.tasksMovingOrgs(list.gaps.moving.join(', '))),
                  if (list.gaps.allMoving) _Line(words.tasksMovingAll),
                  Expanded(child: _rows(list)),
                ] else if (snapshot.hasError) ...[
                  _Line(words.tasksUnreadList),
                  Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: NoticeMeasures.padding,
                    ),
                    child: ChoiceButtons([
                      (
                        label: words.retry,
                        primary: false,
                        onPressed: widget.tasks.refresh,
                      ),
                    ]),
                  ),
                ],
              ],
            );
          },
        ),
      ),
    );
  }

  Future<void> _chooseOrg() async {
    final pick = await chooseOrgFilter(context, _orgs, _org, _openCount);
    if (pick == null || !mounted || pick.org?.slug == _org?.slug) return;
    setState(() {
      _org = pick.org;
      _list = null;
      _done = false;
      _lists = widget.tasks.watch(org: _org?.slug);
    });
  }

  /// How many are open in [org], or anywhere where null.
  Future<int?> _openCount(TaskOrg? org) async {
    try {
      final list = await widget.tasks.watch(org: org?.slug).first;
      return list.openCount;
    } on Exception catch (error) {
      debugPrint('count unread: ${error.runtimeType}');
      return null;
    }
  }

  /// The finished ones are read once they are looked at.
  void _choose(int index) {
    setState(() => _done = index == 1);
    if (_done && (_list?.done.isEmpty ?? false)) {
      unawaited(widget.tasks.more(done: true));
    }
  }

  /// One builder per row, so only what is in sight is drawn, and a page
  /// is read as the end of what is held comes into sight.
  Widget _rows(TaskList list) {
    final tasks = _done ? list.done : list.open;
    final more = _done ? list.moreDone : list.moreOpen;
    if (tasks.isEmpty && !more) {
      return list.gaps.none
          ? Notice(Words.of(context).tasksNone)
          : const SizedBox.shrink();
    }
    return ListView.builder(
      // Each side keeps its own place.
      key: PageStorageKey(_done),
      padding: EdgeInsets.only(bottom: MediaQuery.paddingOf(context).bottom),
      itemCount: tasks.length + (more ? 1 : 0),
      itemBuilder: (_, index) => index == tasks.length
          ? _More(
              key: ValueKey((_done, tasks.length)),
              onMore: () => widget.tasks.more(done: _done),
            )
          : _TaskRow(
              tasks[index],
              key: ValueKey((tasks[index].org, tasks[index].id)),
              now: widget.now,
              onOpen: () => widget.onOpen(tasks[index]),
            ),
    );
  }
}

/// Asks for the next page once it is near enough to be built.
class _More extends StatefulWidget {
  const _More({super.key, required this.onMore});

  final Future<void> Function() onMore;

  @override
  State<_More> createState() => _MoreState();
}

class _MoreState extends State<_More> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback(
      (_) => unawaited(widget.onMore()),
    );
  }

  @override
  Widget build(BuildContext context) => const SizedBox(height: 1);
}

/// A line saying what is not shown.
class _Line extends StatelessWidget {
  const _Line(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(
      horizontal: TaskMeasures.side,
      vertical: ChatRowMeasures.markGap,
    ),
    child: Text(
      text,
      style: HomeMeasures.unknown.style(paletteOf(context).mutedForeground),
    ),
  );
}

class _Header extends StatelessWidget {
  const _Header(this.title, {this.onNew});

  final String title;
  final VoidCallback? onNew;

  @override
  Widget build(BuildContext context) => Container(
    constraints: const BoxConstraints(minHeight: ChatHeaderMeasures.minHeight),
    padding: const EdgeInsets.only(left: ChatHeaderMeasures.start),
    child: Row(
      children: [
        const BackArrow(),
        Expanded(
          child: Semantics(
            header: true,
            child: Text(
              title,
              style: TaskMeasures.title.style(paletteOf(context).foreground),
              textScaler: MediaQuery.textScalerOf(context)
                  .clamp(maxScaleFactor: ChatHeaderMeasures.maxTextScale),
            ),
          ),
        ),
        if (onNew case final onNew?)
          IconButton(
            onPressed: onNew,
            tooltip: Words.of(context).newTask,
            icon: Line(
              LineIcon.plus,
              size: MenuMeasures.icon,
              color: paletteOf(context).foreground,
            ),
          ),
      ],
    ),
  );
}

class _TaskRow extends StatelessWidget {
  const _TaskRow(
    this.task, {
    super.key,
    required this.now,
    required this.onOpen,
  });

  final VoidCallback? onOpen;

  final TaskSummary task;
  final DateTime Function() now;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final time = taskTime(task.at, now(), words);
    final started = startSays(task.stage, task.start, now(), words);
    final stage =
        started?.words ??
        switch (task.stage) {
          TaskStage.yours => words.titleYourTurn,
          TaskStage.delivered => words.stageDelivered,
          TaskStage.doing => words.stageDoing,
          TaskStage.waiting => words.stageWaiting,
          TaskStage.done => words.stageDone,
        };
    return MergeSemantics(
      child: InkWell(
        onTap: onOpen,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: TaskMeasures.row),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: TaskMeasures.side),
            child: Row(
              children: [
                switch (task.who.look) {
                  final look? => BotAvatar(
                    look: look,
                    state: null,
                    size: ChatRowMeasures.face,
                  ),
                  null => InitialAvatar(
                    task.who.name,
                    size: ChatRowMeasures.face,
                  ),
                },
                const SizedBox(width: ChatRowMeasures.faceGap),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      ConstrainedBox(
                        constraints: const BoxConstraints(
                          minHeight: ChatRowMeasures.nameLine,
                        ),
                        child: Row(
                          spacing: ChatRowMeasures.timeGap,
                          children: [
                            Expanded(
                              child: Text(
                                task.title,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: ChatRowMeasures.name.style(
                                  palette.foreground,
                                ),
                              ),
                            ),
                            Text(
                              time,
                              style: ChatRowMeasures.time.style(muted),
                            ),
                          ],
                        ),
                      ),
                      ConstrainedBox(
                        constraints: const BoxConstraints(
                          minHeight: ChatRowMeasures.previewLine,
                        ),
                        child: Row(
                          spacing: ChatRowMeasures.markGap,
                          children: [
                            Expanded(
                              child: Text(
                                task.who.name,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: ChatRowMeasures.preview.style(muted),
                              ),
                            ),
                            Text(
                              stage,
                              style: task.stage == TaskStage.yours
                                  ? TaskMeasures.yours.style(palette.foreground)
                                  : TaskMeasures.stage.style(muted),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
