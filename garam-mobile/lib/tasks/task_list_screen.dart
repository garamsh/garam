import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../design/back_arrow.dart';
import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/segments.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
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

  /// Opens a task that [TaskSummary.asks].
  final ValueChanged<TaskSummary> onOpen;

  final TasksPort tasks;
  final DateTime Function() now;

  @override
  State<TaskListScreen> createState() => _TaskListScreenState();
}

class _TaskListScreenState extends State<TaskListScreen> {
  late final Stream<TaskList> _lists = widget.tasks.watch();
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
          stream: _lists,
          builder: (context, snapshot) {
            final list = snapshot.data;
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                _Header(
                  words.tasksTitle,
                  onNew: _orgs.isEmpty ? null : () => widget.onNew(_orgs),
                ),
                if (list != null) ...[
                  Segments(
                    bottom: TaskMeasures.segmentsBottom,
                    top: TaskMeasures.segmentsTop,
                    labels: [
                      words.tasksOpen(list.openCount),
                      words.tasksDone(list.doneCount),
                    ],
                    chosen: _done ? 1 : 0,
                    onChoose: (index) => setState(() => _done = index == 1),
                  ),
                  Expanded(child: _rows(_done ? list.done : list.open)),
                ],
              ],
            );
          },
        ),
      ),
    );
  }

  /// One builder per row, so only what is in sight is drawn.
  Widget _rows(List<TaskSummary> tasks) => tasks.isEmpty
      ? Notice(Words.of(context).tasksNone)
      : ListView.builder(
          // Each side keeps its own place.
          key: PageStorageKey(_done),
          padding: EdgeInsets.only(
            bottom: MediaQuery.paddingOf(context).bottom,
          ),
          itemCount: tasks.length,
          itemBuilder: (_, index) => _TaskRow(
            tasks[index],
            key: ValueKey(tasks[index].id),
            now: widget.now,
            onOpen: tasks[index].asks
                ? () => widget.onOpen(tasks[index])
                : null,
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
    final stage = switch (task.stage) {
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
