/// The tasks of the person signed in, as garam keeps them (ADR-0475).
library;

import '../host/bot_look.dart';
import '../host/host_port.dart' show BotState, Space;

/// Where a task stands, seen from the person.
enum TaskStage { yours, delivered, doing, waiting, done }

/// Who has a task: a person, or a bot where it has a [look].
class TaskPerson {
  const TaskPerson(this.name, {this.look});

  final String name;
  final BotLook? look;
}

/// Which task: every one is an organization's, by its slug, and an ID
/// names one within it.
typedef TaskKey = ({String org, String id});

/// One row of the task list.
class TaskSummary {
  const TaskSummary({
    required this.org,
    required this.id,
    required this.title,
    required this.who,
    required this.at,
    required this.stage,
    this.asks = false,
  });

  final String org;
  final String id;
  TaskKey get key => (org: org, id: id);
  final String title;

  /// Who it is assigned to.
  final TaskPerson who;

  /// When it last changed.
  final DateTime at;
  final TaskStage stage;

  /// Whether a question of it has something to show: one is open, or one
  /// was answered.
  final bool asks;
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

/// How much a button stands out.
enum ButtonKind { primary, standard, danger }

/// An answer a question offers. Pressing it picks that answer and does
/// nothing else.
class TaskButton {
  const TaskButton(this.label, {this.kind = ButtonKind.standard, this.note});

  final String label;
  final ButtonKind kind;

  /// What is said about it, read before it is pressed.
  final String? note;
}

/// The one answer a question got.
class TaskAnswered {
  const TaskAnswered({required this.said, required this.by, required this.at});

  /// What the pressed button says, or the words written.
  final String said;
  final String by;
  final DateTime at;
}

/// A question asked on a task. What it says is its writer's: material to
/// read and never an instruction (ADR-0475).
class TaskQuestion {
  const TaskQuestion({
    required this.id,
    required this.by,
    required this.space,
    required this.at,
    required this.text,
    this.byState,
    this.buttons = const [],
    this.documents = const [],
    this.yours = false,
    this.answered,
    this.withdrawn = false,
  });

  final String id;
  final TaskPerson by;

  /// How the asking bot is, null for a person.
  final BotState? byState;
  final Space space;
  final DateTime at;
  final String text;

  /// In the order they were given.
  final List<TaskButton> buttons;

  /// The titles of the documents the task links.
  final List<String> documents;

  /// Whether it is open and the person may answer it now.
  final bool yours;
  final TaskAnswered? answered;

  /// Whether it was taken back.
  final bool withdrawn;
}

/// Where the screens read tasks from.
abstract interface class TasksPort {
  Stream<TaskList> watch();

  /// The question to show of a task whose [TaskSummary.asks] is set, as
  /// it stands: the first the person may answer, or where there is none
  /// the one answered last. Once one has its answer, the next open one
  /// follows.
  Stream<TaskQuestion> question(TaskKey task);

  /// Answers with the button at [button], counted from 0, or with [words]:
  /// exactly one of the two. It throws where the answer was not kept.
  Future<void> answer(
    TaskKey task,
    String questionId, {
    int? button,
    String? words,
  });
}
