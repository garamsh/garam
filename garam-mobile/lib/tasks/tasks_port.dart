/// The tasks of the person signed in, as garam keeps them (ADR-0475).
library;

import '../api/gaps.dart';
import '../comments/comments_port.dart' show Mentionable;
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
/// How a bot's start on a task stands (ADR-0481). [state] and [reason]
/// are open: nothing is drawn of a state not known here.
class TaskStart {
  const TaskStart(this.state, {this.reason, this.since, this.until});

  final String state;

  /// Of `waiting`, what holds it, where the reader may be told.
  final String? reason;

  /// Since when the state holds, and when a held one is to start, both
  /// in the phone's time.
  final DateTime? since, until;
}

class TaskSummary {
  const TaskSummary({
    required this.org,
    required this.id,
    required this.title,
    required this.who,
    required this.at,
    required this.stage,
    this.asks = false,
    required this.requester,
    required this.orgName,
    this.inTurn = false,
    this.start,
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

  /// Who asked for it.
  final TaskPerson requester;
  final String orgName;

  /// Whether the person's turn lists it: they are its assignee, it is not
  /// done, and it is not in review on another (ADR-0496).
  final bool inTurn;
  final TaskStart? start;
}

/// The open tasks and the finished ones, in the order to show. A count is
/// of all there are, which may be more than are held.
class TaskList {
  const TaskList({
    required this.open,
    required this.done,
    required this.openCount,
    required this.doneCount,
    this.moreOpen = false,
    this.moreDone = false,
    this.gaps = const Gaps(),
  });

  final List<TaskSummary> open, done;
  final int openCount, doneCount;

  /// Whether there are tasks of either that were not read yet.
  final bool moreOpen, moreDone;
  final Gaps gaps;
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
    this.outside = true,
    this.withdrawal,
  });

  /// Set where the person asked it and may take it back.
  final Withdrawal? withdrawal;

  /// The same once it was taken back here.
  TaskQuestion takenBack() => TaskQuestion(
    id: id,
    by: by,
    byState: byState,
    space: space,
    at: at,
    text: text,
    documents: documents,
    withdrawn: true,
    outside: outside,
  );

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

  /// Whether words from outside the organization are in it, or it cannot
  /// be told. True where garam does not say.
  final bool outside;
}

/// What taking a question back does.
class Withdrawal {
  const Withdrawal({required this.answerer, this.resumes = false});

  /// Who can no longer answer.
  final String answerer;

  /// Whether the task goes back to being done, which it does where its
  /// assignee asked.
  final bool resumes;
}

/// Linked documents the assignee of a task cannot read, which the person
/// may share with them.
class TaskShare {
  const TaskShare({
    required this.task,
    required this.assignee,
    required this.name,
    required this.documents,
  });

  final TaskKey task;

  /// The assignee's GRN and name.
  final String assignee, name;
  final List<TaskDocument> documents;

  TaskShare only(List<TaskDocument> left) =>
      TaskShare(task: task, assignee: assignee, name: name, documents: left);
}

/// An organization a task can be made in.
class TaskOrg {
  const TaskOrg({required this.slug, required this.name});

  final String slug;
  final String name;
}

/// A member or a bot a task can be given to.
class TaskAssignee {
  const TaskAssignee(this.ref, this.person, {this.me = false});

  /// What names them in a request.
  final String ref;
  final TaskPerson person;

  /// Whether it is the person signed in.
  final bool me;
}

/// A document a task can link.
class TaskDocument {
  const TaskDocument(this.link, this.title);

  final String link;
  final String title;
}

/// What a new task of one organization can be made of. The person
/// signed in is among the assignees.
class TaskChoices {
  const TaskChoices({required this.assignees, this.documents = const []});

  final List<TaskAssignee> assignees;
  final List<TaskDocument> documents;
}

/// A task as it is sent. [id] is drawn by the maker: the same request
/// sent again makes no second task (ADR-0475).
class NewTask {
  const NewTask({
    required this.id,
    required this.title,
    required this.assignee,
    this.text = '',
    this.due,
    this.links = const [],
    this.buttons = const [],
  });

  final String id, title, assignee;

  /// The task's body, or where there are [buttons] the question they
  /// answer.
  final String text;

  /// A day, with no time in it.
  final DateTime? due;
  final List<String> links;
  final List<TaskButton> buttons;
}

/// A step on a task, but for giving it to someone.
enum TaskStep { take, handBack, finish, reopen }

/// A document a task links. [title] is null where the person may not
/// read it.
class TaskLinked {
  const TaskLinked(this.link, this.title);

  final String link;
  final String? title;
}

/// One task as its own screen shows it. What the person may do to it is
/// what garam says they may, and nothing worked out here.
class OpenTask {
  const OpenTask({
    required this.key,
    required this.orgName,
    required this.title,
    required this.stage,
    required this.assignee,
    this.assigneeRef,
    required this.requester,
    required this.over,
    required this.version,
    this.text = '',
    this.unreadable = false,
    this.due,
    this.steps = const {},
    this.assigns = false,
    this.writes = false,
    this.deletes = false,
    this.documents = const [],
    this.start,
    this.question,
    this.asked = false,
    this.people = const [],
  });

  /// Whether the person asked for it, who may delete its comments.
  final bool asked;

  /// Whom a comment on it can call, the person themself not among them.
  final List<Mentionable> people;

  final TaskKey key;
  final String orgName, title;

  /// Markdown, as its writers wrote it.
  final String text;

  /// Whether what it says does not open.
  final bool unreadable;
  final TaskStage stage;
  final TaskPerson assignee, requester;

  /// What names the assignee among those a task can go to.
  final String? assigneeRef;

  /// A day, or a moment in the phone's time.
  final DateTime? due;

  /// The steps the person may take now.
  final Set<TaskStep> steps;

  /// Whether they may give it to someone else.
  final bool assigns;

  /// Whether they may change its due day and links.
  final bool writes;
  final bool deletes;

  /// Its last move and version as read, which a change is made over.
  final String over;
  final int version;
  final List<TaskLinked> documents;

  /// The first question the person may answer, or where there is none
  /// the one answered last, or one taken back.
  final TaskQuestion? question;
  final TaskStart? start;
}

/// The task is not there, or no longer the person's to read.
class TaskGone implements Exception {
  const TaskGone();
}

/// No answer came, so the task may have been made or changed all the
/// same.
class TaskUnsure implements Exception {
  const TaskUnsure();
}

/// The task was not made, or the answer not kept, or nothing was read.
class TaskRefused implements Exception {
  const TaskRefused({
    this.notHere = false,
    this.changed = false,
    this.moving = false,
    this.reassigned = false,
  });

  /// Whether someone else has the task now.
  final bool reassigned;

  /// The organization's tasks are being moved.
  final bool moving;

  /// The organization does not have tasks yet.
  final bool notHere;

  /// Whether the task was changed since it was read.
  final bool changed;
}

/// Where the screens read tasks from.
abstract interface class TasksPort {
  /// Every task, or with [org], an organization's slug, only its.
  Stream<TaskList> watch({String? org});

  /// Reads further into the open tasks, or the [done] ones.
  Future<void> more({bool done = false});

  /// Reads again what is watched.
  Future<void> refresh();

  /// The question to show of a task whose [TaskSummary.asks] is set, as
  /// it stands: the first the person may answer, or where there is none
  /// the one answered last. Once one has its answer, the next open one
  /// follows.
  Stream<TaskQuestion> question(TaskKey task);

  /// One task as it stands, read again after each change made here. It
  /// errs with [TaskGone] or [TaskRefused].
  Stream<OpenTask> open(TaskKey task);

  /// Takes a step. [note] is why, which [TaskStep.handBack] needs.
  Future<void> step(OpenTask task, TaskStep step, {String? note});

  /// Gives it to the [TaskAssignee.ref] of one of its organization. It
  /// answers what can be shared with them.
  Future<TaskShare?> assign(OpenTask task, String assignee);

  /// Changes the title or the text over the version read. Only what is
  /// given changes.
  Future<void> write(OpenTask task, {String? title, String? text});

  /// Takes back a question the person asked.
  Future<void> withdraw(OpenTask task, String questionId);

  /// Shares the page at [link] with the assignee of [asked], that page
  /// alone and to edit. It throws as a change does.
  Future<void> share(TaskShare asked, String link);

  /// Sets the due day, or takes it off where null.
  Future<void> setDue(OpenTask task, DateTime? due);

  /// Links a document, or takes its link off where not [on].
  Future<TaskShare?> link(OpenTask task, String link, {required bool on});

  Future<void> delete(OpenTask task);

  /// The organizations of the person. A task is made in one of them.
  Future<List<TaskOrg>> orgs();

  Future<TaskChoices> choices(String org);

  /// Throws where the task was not made, and [TaskUnsure] where that
  /// cannot be told.
  Future<TaskShare?> create(String org, NewTask task);

  /// Answers with the button at [button], counted from 0, or with
  /// [words]: exactly one of the two. It throws where the answer was
  /// not kept, and [TaskUnsure] where that cannot be told.
  Future<void> answer(
    TaskKey task,
    String questionId, {
    int? button,
    String? words,
  });
}
