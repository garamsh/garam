import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../design/back_arrow.dart';
import '../design/bot_avatar.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/notice.dart';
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
  });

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
                _Header(words.tasksTitle),
                if (list != null) ...[
                  _Segments(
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
  const _Header(this.title);

  final String title;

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
      ],
    ),
  );
}

class _Segments extends StatelessWidget {
  const _Segments({
    required this.labels,
    required this.chosen,
    required this.onChoose,
  });

  final List<String> labels;
  final int chosen;
  final ValueChanged<int> onChoose;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final raised = Theme.of(context).brightness == Brightness.dark
        ? Color.alphaBlend(
            palette.foreground.withValues(alpha: TaskMeasures.raisedTint),
            palette.background,
          )
        : palette.background;
    return Container(
      margin: const EdgeInsets.fromLTRB(
        TaskMeasures.side,
        TaskMeasures.segmentsTop,
        TaskMeasures.side,
        TaskMeasures.segmentsBottom,
      ),
      padding: const EdgeInsets.symmetric(horizontal: TaskMeasures.segmentsPad),
      constraints: const BoxConstraints(minHeight: TaskMeasures.segments),
      decoration: BoxDecoration(
        color: palette.muted,
        borderRadius: BorderRadius.circular(TaskMeasures.segmentsRadius),
      ),
      child: Row(
        children: [
          for (final (index, label) in labels.indexed)
            Expanded(
              child: Semantics(
                container: true,
                button: true,
                selected: index == chosen,
                child: InkWell(
                  onTap: () => onChoose(index),
                  // As tall as the whole to press, drawn inside it.
                  child: Container(
                    constraints: const BoxConstraints(
                      minHeight:
                          TaskMeasures.segments - 2 * TaskMeasures.segmentsPad,
                    ),
                    margin: const EdgeInsets.symmetric(
                      vertical: TaskMeasures.segmentsPad,
                    ),
                    alignment: Alignment.center,
                    decoration: index == chosen
                        ? BoxDecoration(
                            color: raised,
                            borderRadius: BorderRadius.circular(
                              TaskMeasures.segmentRadius,
                            ),
                          )
                        : null,
                    child: Text(
                      label,
                      textAlign: TextAlign.center,
                      style: index == chosen
                          ? TaskMeasures.chosen.style(palette.foreground)
                          : TaskMeasures.other.style(palette.mutedForeground),
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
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
