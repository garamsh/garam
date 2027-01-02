/// What a bot's start on a task says where its stage is drawn.
library;

import '../l10n/app_localizations.dart';
import 'tasks_port.dart';

/// The words, and the stage whose mark goes with them. Null where the
/// stage says it all: the reader's own turn, a task done, and a state
/// not known here.
({TaskStage mark, String words})? startSays(
  TaskStage stage,
  TaskStart? start,
  DateTime now,
  Words words,
) {
  if (start == null || stage == TaskStage.yours || stage == TaskStage.done) {
    return null;
  }
  if (start.state == 'running') {
    final minutes = switch (start.since) {
      final since? => now.difference(since).inMinutes,
      null => 0,
    };
    return (
      mark: TaskStage.doing,
      words: minutes > 0 ? words.startWorkingFor(minutes) : words.startWorking,
    );
  }
  if (start.state != 'waiting') return null;
  String two(int n) => '$n'.padLeft(2, '0');
  return (
    mark: TaskStage.waiting,
    words: switch ((start.reason, start.until)) {
      ('starting', _) => words.startPreparing,
      ('turn', _) => words.startTurn,
      ('away', _) => words.startAway,
      ('limit', final until?) => words.startLimit(
        '${two(until.hour)}:${two(until.minute)}',
      ),
      _ => words.startWaiting,
    },
  );
}
