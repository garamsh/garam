/// The tasks of the person signed in, as garam keeps them (ADR-0475).
library;

import '../host/bot_look.dart';

/// Where a task stands, seen from the person.
enum TaskStage { yours, delivered, doing, waiting, done }

/// Who has a task: a person, or a bot where it has a [look].
class TaskPerson {
  const TaskPerson(this.name, {this.look});

  final String name;
  final BotLook? look;
}

/// One row of the task list.
class TaskSummary {
  const TaskSummary({
    required this.id,
    required this.title,
    required this.who,
    required this.at,
    required this.stage,
  });

  final String id;
  final String title;
  final TaskPerson who;

  /// When it last changed.
  final DateTime at;
  final TaskStage stage;
}

/// The open tasks and the finished ones, in the order to show. A count is
/// of all there are, which may be more than are held.
class TaskList {
  const TaskList({
    required this.open,
    required this.done,
    required this.openCount,
    required this.doneCount,
  });

  final List<TaskSummary> open, done;
  final int openCount, doneCount;
}

/// Where the screens read tasks from.
abstract interface class TasksPort {
  Stream<TaskList> watch();
}
