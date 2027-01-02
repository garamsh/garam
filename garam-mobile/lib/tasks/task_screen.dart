import 'dart:async';

import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../auth/lock_gate.dart';
import '../comments/comment_row.dart';
import '../comments/comments_port.dart';
import '../comments/reply.dart';
import '../cowork/cowork_port.dart';
import '../cowork/link_sheet.dart';
import '../cowork/page_blocks.dart';
import '../cowork/page_body.dart';
import '../cowork/page_screen.dart';
import '../design/back_arrow.dart';
import '../design/choice_buttons.dart';
import '../design/head_button.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/stage_glyph.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'edit_task_screen.dart';
import 'question_screen.dart';
import 'share_sheet.dart';
import 'task_list_screen.dart' show taskTime;
import 'task_sheet_rows.dart';
import 'task_sheets.dart';
import 'task_start.dart';
import 'tasks_port.dart';

/// The most documents a task links.
const _linkLimit = 20;

/// The day a task is due by, in words.
String dueSays(DateTime? due, DateTime now, Words words) {
  if (due == null) return words.openNoDue;
  if (DateUtils.isSameDay(due, now)) return words.coworkToday;
  if (DateUtils.isSameDay(due, DateTime(now.year, now.month, now.day - 1))) {
    return words.yesterday;
  }
  return DateFormat.MMMd(words.localeName).format(due);
}

/// One task, whole: what it says, where it stands, who has it, its
/// question, documents and comments, and what can be done to it.
class TaskScreen extends StatefulWidget {
  const TaskScreen({
    super.key,
    required this.tasks,
    required this.comments,
    required this.cowork,
    required this.task,
    required this.now,
    this.openLink = openInBrowser,
  });

  final TasksPort tasks;

  /// Absent where comments cannot be read, and then none are shown.
  final CommentsPort? comments;
  final CoworkPort cowork;
  final TaskKey task;
  final DateTime Function() now;
  final LinkOpener openLink;

  @override
  State<TaskScreen> createState() => _TaskScreenState();
}

class _TaskScreenState extends State<TaskScreen> {
  late final _reply = ReplyDraft()..addListener(() => setState(() {}));

  /// The words a comment is changed to, apart from the one being
  /// written, which stays.
  late final _edit = ReplyDraft()..addListener(() => setState(() {}));

  /// The comment being changed, and what it said when that began.
  String? _editing;
  var _before = '';

  /// What is said where a comment was not deleted.
  String? _talkProblem;

  /// The question taken back here.
  TaskQuestion? _takenBack;
  StreamSubscription<OpenTask>? _reading;
  OpenTask? _task;
  CommentTalk? _talk;

  /// What the last read of the task failed with.
  Object? _failed;
  var _talkUnread = false;
  var _shut = false;
  var _started = false;
  var _asked = 0;
  var _busy = false;

  /// What is said where a change did not go.
  String? _problem;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final shut = LockShut.of(context);
    if (shut == _shut && _started) return;
    _shut = shut;
    _started = true;
    if (shut) {
      // A locked app keeps no words of the task.
      unawaited(_reading?.cancel());
      _reading = null;
      _asked++;
      _task = null;
      _talk = null;
      _takenBack = null;
      _editing = null;
      _edit.words.clear();
    } else {
      unawaited(_read());
    }
  }

  @override
  void dispose() {
    unawaited(_reading?.cancel());
    _reply.dispose();
    _edit.dispose();
    super.dispose();
  }

  /// Completes with the first answer.
  Future<void> _read() {
    unawaited(_reading?.cancel());
    final answered = Completer<void>();
    void done() {
      if (!answered.isCompleted) answered.complete();
    }

    _reading = widget.tasks
        .open(widget.task)
        .listen(
          (task) {
            setState(() {
              _task = task;
              _failed = null;
            });
            unawaited(_readTalk());
            done();
          },
          onError: (Object error) {
            setState(() {
              if (error is TaskGone) {
                _task = null;
                _talk = null;
              }
              _failed = error;
            });
            done();
          },
          onDone: done,
        );
    return answered.future;
  }

  CommentPlace _place(OpenTask task) => CommentPlace(
    org: task.key.org,
    orgName: task.orgName,
    id: task.key.id,
    task: true,
  );

  Future<void> _readTalk() async {
    final task = _task;
    final comments = widget.comments;
    if (task == null || comments == null) return;
    final asked = ++_asked;
    try {
      final talk = await comments.read(_place(task));
      if (!mounted || asked != _asked) return;
      setState(() {
        _talk = talk;
        _talkUnread = false;
      });
    } on CoworkRefused {
      if (!mounted || asked != _asked) return;
      setState(() => _talkUnread = true);
    }
  }

  Future<void> _send() async {
    final task = _task;
    final comments = widget.comments;
    if (task == null || comments == null) return;
    await _reply.send(
      comments,
      _place(task),
      _talk,
      Words.of(context),
      then: _readTalk,
    );
  }

  /// Carries out one change, answering what to say where it did not go.
  Future<ChangeEnd> _change(Future<void> Function() change) async {
    if (_busy) return const ChangeSkipped();
    final words = Words.of(context);
    setState(() {
      _busy = true;
      _problem = null;
    });
    String? problem;
    try {
      await change();
    } on TaskUnsure {
      problem = words.openUnsure;
    } on TaskRefused catch (refused) {
      problem = refused.moving
          ? words.tasksMovingRetry
          : refused.changed
          ? words.openChanged
          : words.openFailed;
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      problem = words.openFailed;
    }
    if (mounted) setState(() => _busy = false);
    return problem == null ? const ChangeDone() : ChangeFailed(problem);
  }

  /// A change whose failure the screen says.
  Future<bool> _do(Future<void> Function() change) async {
    final end = await _change(change);
    if (end case ChangeFailed(:final problem) when mounted) {
      setState(() => _problem = problem);
    }
    return end is ChangeDone;
  }

  Future<void> _step(OpenTask task, TaskStep step) =>
      _do(() => widget.tasks.step(task, step));

  Future<void> _chooseState(OpenTask task) async {
    final words = Words.of(context);
    Widget glyph(TaskStage stage) =>
        StageGlyph(stage, size: TaskScreenMeasures.sheetIcon);
    final step = await chooseRow<TaskStep>(context, [
      if (task.steps.contains(TaskStep.take))
        (
          value: TaskStep.take,
          leading: glyph(TaskStage.doing),
          label: words.openTake,
        ),
      if (task.steps.contains(TaskStep.handBack))
        (
          value: TaskStep.handBack,
          leading: glyph(TaskStage.waiting),
          label: words.openHandBack,
        ),
      if (task.steps.contains(TaskStep.finish))
        (
          value: TaskStep.finish,
          leading: glyph(TaskStage.done),
          label: words.openFinish,
        ),
    ]);
    if (step == null || !mounted) return;
    if (step == TaskStep.handBack) {
      await writeHandBack(
        context,
        (reason) => _change(
          () => widget.tasks.step(task, TaskStep.handBack, note: reason),
        ),
      );
    } else {
      await _step(task, step);
    }
  }

  Future<void> _chooseAssignee(OpenTask task) async {
    List<TaskAssignee>? assignees;
    await _do(
      () async =>
          assignees = (await widget.tasks.choices(task.key.org)).assignees,
    );
    final found = assignees;
    if (found == null || !mounted) return;
    final chosen = await chooseAssignee(
      context,
      found,
      found.where((one) => one.ref == task.assigneeRef).firstOrNull,
    );
    if (chosen == null || chosen.ref == task.assigneeRef) return;
    TaskShare? share;
    await _do(() async {
      share = await widget.tasks.assign(task, chosen.ref);
    });
    await _askShare(share);
  }

  Future<void> _askShare(TaskShare? share) async {
    if (share == null || !mounted || _shut) return;
    await askShare(context, widget.tasks, share);
  }

  Future<void> _chooseDue(OpenTask task) async {
    final day = await chooseDay(
      context,
      today: widget.now(),
      chosen: task.due,
      clearable: task.due != null,
    );
    if (day == null) return;
    await _do(() => widget.tasks.setDue(task, day == noDay ? null : day));
  }

  /// Whether the title and text can be written over, which words that
  /// do not open cannot.
  static bool _editable(OpenTask task) => task.writes && !task.unreadable;

  Future<void> _chooseMore(OpenTask task) async {
    final words = Words.of(context);
    final palette = paletteOf(context);
    Widget icon(LineIcon icon, Color color) =>
        Line(icon, size: TaskScreenMeasures.sheetIcon, color: color);
    final edit = await chooseRow<bool>(
      context,
      [
        if (_editable(task))
          (
            value: true,
            leading: icon(LineIcon.pencil, palette.mutedForeground),
            label: words.taskEdit,
          ),
        if (task.deletes)
          (
            value: false,
            leading: icon(LineIcon.trash, palette.danger),
            label: words.openDelete,
          ),
      ],
      danger: {false},
    );
    if (edit == null || !mounted) return;
    if (edit) return _editTask(task);
    final sure = await askSure(
      context,
      title: words.openDeleteAsk,
      about: words.openDeleteAbout,
      yes: words.openDelete,
    );
    if (!sure || !mounted) return;
    final navigator = Navigator.of(context);
    if (await _do(() => widget.tasks.delete(task)) && mounted) {
      navigator.pop();
    }
  }

  Future<void> _editTask(OpenTask task) async {
    final words = Words.of(context);
    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => EditTaskScreen(
          title: task.title,
          text: task.text,
          save: (title, text) async {
            final end = await _change(
              () => widget.tasks.write(task, title: title, text: text),
            );
            return switch (end) {
              ChangeFailed(:final problem) when problem == words.openChanged =>
                ChangeFailed(words.editStale),
              _ => end,
            };
          },
        ),
      ),
    );
  }

  Future<void> _withdraw(OpenTask task, TaskQuestion question) async {
    final words = Words.of(context);
    final withdrawal = question.withdrawal!;
    final after = withdrawal.resumes
        ? words.withdrawResumes
        : words.withdrawStays;
    final sure = await askSure(
      context,
      title: words.withdrawAsk,
      about: '${words.withdrawAbout(withdrawal.answerer)}\n$after',
      yes: words.withdrawYes,
    );
    if (!sure || !mounted) return;
    final end = await _change(() => widget.tasks.withdraw(task, question.id));
    if (!mounted) return;
    setState(() {
      switch (end) {
        case ChangeDone():
          _takenBack = question.takenBack();
        // Where it was answered meanwhile, the answer read again says so.
        case ChangeFailed(:final problem) when problem != words.openChanged:
          _problem = problem;
        case ChangeFailed() || ChangeSkipped():
      }
    });
  }

  Future<void> _chooseComment(OpenTask task, Said said) async {
    final words = Words.of(context);
    final palette = paletteOf(context);
    Widget icon(LineIcon icon, Color color) =>
        Line(icon, size: TaskScreenMeasures.sheetIcon, color: color);
    final edit = await chooseRow<bool>(
      context,
      [
        if (said.mine && !said.unreadable)
          (
            value: true,
            leading: icon(LineIcon.pencil, palette.mutedForeground),
            label: words.commentEdit,
          ),
        (
          value: false,
          leading: icon(LineIcon.trash, palette.danger),
          label: words.openDelete,
        ),
      ],
      danger: {false},
    );
    if (edit == null || !mounted) return;
    if (edit) {
      if (!await _leaveEdit() || !mounted) return;
      _edit.start(said.body);
      _before = _edit.body;
      return setState(() {
        _editing = said.id;
        _talkProblem = null;
      });
    }
    final sure = await askSure(
      context,
      title: words.commentDeleteAsk,
      about: words.commentDeleteAbout,
      yes: words.openDelete,
    );
    if (!sure || !mounted) return;
    setState(() => _talkProblem = null);
    try {
      await widget.comments!.delete(_place(task), said.id);
    } on ReplyUnsure {
      _talkProblem = words.commentChangeUnsure;
    } on ReplyRefused {
      _talkProblem = words.commentChangeFailed;
    }
    if (!mounted) return;
    setState(() {
      if (_talkProblem == null && _editing == said.id) _editing = null;
    });
    await _readTalk();
  }

  Future<void> _sendChange(OpenTask task) async {
    final comment = _editing;
    final comments = widget.comments;
    if (comment == null || comments == null) return;
    // Words left as they were are not sent.
    if (_edit.body == _before) return setState(() => _editing = null);
    final kept = await _edit.change(
      comments,
      _place(task),
      comment,
      Words.of(context),
      then: _readTalk,
    );
    if (kept && mounted && _editing == comment) {
      setState(() => _editing = null);
    }
  }

  /// Ends the changing of a comment, asking first where its words were
  /// changed. False where the person goes on with it.
  Future<bool> _leaveEdit() async {
    final comment = _editing;
    if (comment == null) return true;
    if (_edit.body != _before) {
      final words = Words.of(context);
      final sure = await askSure(
        context,
        title: words.editDiscardAsk,
        about: words.editDiscardAbout,
        no: words.editKeep,
        yes: words.editDiscard,
      );
      if (!sure || !mounted) return false;
    }
    if (_editing == comment) setState(() => _editing = null);
    return true;
  }

  Future<void> _chooseLink(OpenTask task) async {
    List<TaskDocument>? documents;
    await _do(
      () async =>
          documents = (await widget.tasks.choices(task.key.org)).documents,
    );
    final found = documents;
    if (found == null || !mounted) return;
    final linked = {for (final one in task.documents) one.link};
    final chosen = await chooseDocument(
      context,
      found,
      linked,
      full: linked.length >= _linkLimit,
    );
    if (chosen == null) return;
    TaskShare? share;
    await _do(() async {
      share = await widget.tasks.link(
        task,
        chosen.link,
        on: !linked.contains(chosen.link),
      );
    });
    await _askShare(share);
  }

  Future<void> _openDocument(OpenTask task, String id) =>
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => PageScreen(
            port: widget.cowork,
            org: CoworkOrg(slug: task.key.org, name: task.orgName),
            id: id,
            now: widget.now,
            openLink: widget.openLink,
          ),
        ),
      );

  Future<void> _follow(String address) async {
    final task = _task;
    if (task == null) return;
    switch (readLink(address)) {
      case PageTarget(:final id):
        await _openDocument(task, id);
      case WebTarget(:final url):
        await askToOpen(context, url, widget.openLink);
      case null:
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final task = _task;
    final failed = _failed;
    final screen = Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _heading(task, words),
            Expanded(
              child: task != null
                  ? RefreshIndicator.adaptive(
                      onRefresh: _read,
                      child: _body(task, words),
                    )
                  : failed == null
                  ? const Center(child: CircularProgressIndicator.adaptive())
                  : failed is TaskGone
                  ? Center(child: Notice(words.commentTaskGone))
                  : _Unread(
                      moving: failed is TaskRefused && failed.moving,
                      onRetry: _read,
                    ),
            ),
            if (task != null && _editing != null) ...[
              if (_edit.problem case final problem?)
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: TaskScreenMeasures.side,
                  ),
                  child: _Line(
                    problem,
                    CommentMeasures.note.style(paletteOf(context).danger),
                  ),
                ),
              ChangeDock(
                _edit,
                people: task.people,
                onSend: () => _sendChange(task),
                onStop: () => unawaited(_leaveEdit()),
              ),
            ],
          ],
        ),
      ),
    );
    return PopScope(
      canPop: _editing == null,
      onPopInvokedWithResult: (popped, _) {
        if (!popped) unawaited(_leaveEdit());
      },
      child: screen,
    );
  }

  Widget _heading(OpenTask? task, Words words) {
    final palette = paletteOf(context);
    final scaler = MediaQuery.textScalerOf(context)
        .clamp(maxScaleFactor: ChatHeaderMeasures.maxTextScale);
    final step = task == null
        ? null
        : task.steps.contains(TaskStep.finish)
        ? TaskStep.finish
        : task.steps.contains(TaskStep.reopen)
        ? TaskStep.reopen
        : null;
    return Container(
      constraints: const BoxConstraints(minHeight: TaskScreenMeasures.bar),
      padding: const EdgeInsets.only(
        left: ChatHeaderMeasures.start,
        right: TaskScreenMeasures.end,
      ),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: palette.border)),
      ),
      child: Row(
        children: [
          const BackArrow(),
          Expanded(
            child: task == null
                ? const SizedBox.shrink()
                : MergeSemantics(
                    child: Row(
                      spacing: TaskScreenMeasures.markGap,
                      children: [
                        OrgMark(task.orgName, size: NewTaskMeasures.orgMark),
                        Expanded(
                          child: Text(
                            task.orgName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            textScaler: scaler,
                            style: TaskScreenMeasures.orgName.style(
                              palette.mutedForeground,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
          ),
          if (task != null && step != null)
            HeadButton(
              step == TaskStep.finish ? words.openFinish : words.openReopen,
              scaler: scaler,
              onPressed: _busy ? null : () => _step(task, step),
              leading: Line(
                step == TaskStep.finish ? LineIcon.check : LineIcon.reopen,
                size: TaskScreenMeasures.headIcon,
                color: palette.foreground,
              ),
            ),
          if (task != null && (task.deletes || _editable(task)))
            IconButton(
              tooltip: words.openMore,
              onPressed: _busy ? null : () => _chooseMore(task),
              padding: EdgeInsets.zero,
              style: const ButtonStyle(
                tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              ),
              constraints: const BoxConstraints.tightFor(
                width: TaskScreenMeasures.more,
                height: TaskScreenMeasures.more,
              ),
              icon: Line(
                LineIcon.more,
                size: TaskScreenMeasures.moreIcon,
                color: palette.mutedForeground,
              ),
            ),
        ],
      ),
    );
  }

  Widget _body(OpenTask task, Words words) {
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final talk = _talk;
    // One taken back here stays said, until another can be answered or
    // taken back.
    final question = switch (task.question) {
      final open?
          when open.id != _takenBack?.id &&
              (open.yours || open.withdrawal != null) =>
        open,
      final other => _takenBack ?? other,
    };
    final now = widget.now();
    final started = startSays(task.stage, task.start, now, words);
    final note = CommentMeasures.note.style(muted);
    final moves =
        task.steps.contains(TaskStep.take) ||
        task.steps.contains(TaskStep.handBack);
    Widget value(String text, [TextStyle? style]) => Flexible(
      child: Text(
        text,
        style: style ?? TaskScreenMeasures.value.style(palette.foreground),
      ),
    );
    final rows = <Widget>[
      Padding(
        padding: const EdgeInsets.only(bottom: TaskScreenMeasures.titleBottom),
        child: Semantics(
          header: true,
          child: Text(
            task.title,
            style: CommentMeasures.title.style(palette.foreground),
          ),
        ),
      ),
      _Property(
        words.openStatus,
        onTap: moves && !_busy ? () => _chooseState(task) : null,
        chevron: moves,
        children: [
          StageGlyph(
            started?.mark ?? task.stage,
            size: TaskScreenMeasures.glyph,
          ),
          value(
            started?.words ??
                switch (task.stage) {
                  TaskStage.yours => words.titleYourTurn,
                  TaskStage.delivered => words.stageDelivered,
                  TaskStage.doing => words.stageDoing,
                  TaskStage.waiting => words.stageWaiting,
                  TaskStage.done => words.stageDone,
                },
            task.stage == TaskStage.yours
                ? TaskScreenMeasures.yours.style(palette.foreground)
                : null,
          ),
        ],
      ),
      _Property(
        words.taskAssignee,
        onTap: task.assigns && !_busy ? () => _chooseAssignee(task) : null,
        chevron: task.assigns,
        children: [
          TaskFace(task.assignee, size: TaskScreenMeasures.face),
          value(task.assignee.name),
        ],
      ),
      _Property(
        words.openRequester,
        children: [
          TaskFace(task.requester, size: TaskScreenMeasures.face),
          value(task.requester.name),
        ],
      ),
      _Property(
        words.taskDue,
        onTap: task.writes && !_busy ? () => _chooseDue(task) : null,
        chevron: task.writes,
        last: true,
        children: [value(dueSays(task.due, now, words))],
      ),
      if (_problem case final problem?)
        _Line(problem, CommentMeasures.note.style(palette.danger)),
      if (_failed != null) _Line(words.openUnread, note),
      if (task.unreadable)
        _Line(words.openUnreadable, note)
      else if (task.text.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(top: TaskScreenMeasures.textTop),
          child: MarkedWords(
            task.text,
            style: TaskScreenMeasures.text.style(palette.foreground),
            onLink: _follow,
          ),
        ),
      if (question != null) _card(task, question, words),
      if (task.documents.isNotEmpty || task.writes)
        _Section(
          words.taskDocument,
          count: task.documents.length,
          action: task.writes
              ? HeadButton(
                  words.openLink,
                  scaler: MediaQuery.textScalerOf(context),
                  onPressed: _busy ? null : () => _chooseLink(task),
                )
              : null,
        ),
      if (task.documents.isNotEmpty) ...[
        const SizedBox(height: TaskScreenMeasures.documentsTop),
        for (final document in task.documents) _document(task, document, words),
        Divider(height: 1, thickness: 1, color: palette.border),
      ],
      if (widget.comments != null)
        _Section(words.openComments, count: talk?.said.length ?? 0),
      for (final (index, said) in (talk?.said ?? const <Said>[]).indexed)
        CommentRow(
          said,
          // Its writer changes and deletes it; whoever asked for the
          // task deletes it.
          onMore: said.mine || task.asked
              ? () => _chooseComment(task, said)
              : null,
          now: widget.now,
          onLink: _follow,
          top: index == 0
              ? TaskScreenMeasures.commentsTop
              : CommentMeasures.gap,
        ),
      if (_talkUnread) ...[
        _Line(words.openCommentsUnread, note),
        ChoiceButtons([
          (label: words.retry, primary: false, onPressed: _readTalk),
        ]),
      ],
      if (_talkProblem case final problem?)
        _Line(problem, CommentMeasures.note.style(palette.danger)),
      // The box a comment is changed in takes its place meanwhile.
      if (talk != null && talk.mayReply && _editing == null)
        Padding(
          padding: const EdgeInsets.only(top: TaskScreenMeasures.boxTop),
          child: ReplyBox(
            _reply,
            people: task.people,
            hint: words.openComment,
            sendLabel: words.openSend,
            onSend: _send,
          ),
        ),
      if (_reply.problem case final problem?)
        _Line(problem, CommentMeasures.note.style(palette.danger)),
      if (_reply.note case final told?) _Line(told, note),
    ];
    return ListView.builder(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: EdgeInsets.fromLTRB(
        TaskScreenMeasures.side,
        TaskScreenMeasures.top,
        TaskScreenMeasures.side,
        TaskScreenMeasures.bottom + MediaQuery.paddingOf(context).bottom,
      ),
      itemCount: rows.length,
      itemBuilder: (_, index) => rows[index],
    );
  }

  Widget _card(OpenTask task, TaskQuestion question, Words words) {
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final answer = switch (question) {
      TaskQuestion(:final answered?) => QuestionAnswered(
        answered,
        now: widget.now,
      ),
      TaskQuestion(withdrawn: true) => Text(
        words.questionWithdrawn,
        style: QuestionMeasures.answered.style(muted),
      ),
      TaskQuestion(yours: true) => QuestionAnswer(
        question,
        key: ValueKey(question.id),
        tasks: widget.tasks,
        task: widget.task,
      ),
      TaskQuestion(withdrawal: _?) => Align(
        alignment: AlignmentDirectional.centerStart,
        child: HeadButton(
          words.withdraw,
          side: TaskScreenMeasures.withdrawSide,
          scaler: MediaQuery.textScalerOf(context),
          onPressed: _busy ? null : () => _withdraw(task, question),
        ),
      ),
      _ => null,
    };
    return Container(
      margin: const EdgeInsets.only(top: TaskScreenMeasures.cardTop),
      padding: const EdgeInsets.fromLTRB(
        TaskScreenMeasures.cardSide,
        TaskScreenMeasures.cardTopPad,
        TaskScreenMeasures.cardSide,
        TaskScreenMeasures.cardBottom,
      ),
      decoration: BoxDecoration(
        border: Border.all(color: palette.border),
        borderRadius: BorderRadius.circular(TaskScreenMeasures.cardRadius),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          MergeSemantics(
            child: Row(
              spacing: TaskScreenMeasures.valueGap,
              children: [
                TaskFace(question.by, size: TaskScreenMeasures.face),
                Expanded(
                  child: Text(
                    question.by.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TaskScreenMeasures.asker.style(palette.foreground),
                  ),
                ),
                Text(
                  taskTime(question.at, widget.now(), words),
                  style: CommentMeasures.time.style(muted),
                ),
              ],
            ),
          ),
          const SizedBox(height: TaskScreenMeasures.cardText),
          Text(
            question.text,
            style: TaskScreenMeasures.text.style(palette.foreground),
          ),
          if (question.outside) ...[
            const SizedBox(height: QuestionMeasures.outsideTop),
            Text(
              words.questionOutside,
              style: QuestionMeasures.outside.style(muted),
            ),
          ],
          if (answer != null) ...[
            const SizedBox(height: TaskScreenMeasures.answerTop),
            answer,
          ],
        ],
      ),
    );
  }

  Widget _document(OpenTask task, TaskLinked document, Words words) {
    final palette = paletteOf(context);
    final title = document.title;
    final prefix = 'grn:${task.key.org}/iam/document/';
    final open = title == null
        ? null
        : () => _openDocument(
            task,
            document.link.substring(prefix.length).split('#').first,
          );
    return MergeSemantics(
      child: Semantics(
        button: open != null,
        child: InkWell(
          onTap: open,
          child: Container(
            constraints: const BoxConstraints(
              minHeight: QuestionMeasures.document,
            ),
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: palette.border)),
            ),
            child: Row(
              spacing: QuestionMeasures.documentGap,
              children: [
                Line(
                  LineIcon.document,
                  size: QuestionMeasures.documentIcon,
                  color: palette.mutedForeground,
                ),
                Expanded(
                  child: Text(
                    title ?? words.openDocHidden,
                    style: QuestionMeasures.documentTitle.style(
                      title == null
                          ? palette.mutedForeground
                          : palette.foreground,
                    ),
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

/// A line said between the parts of the task.
class _Line extends StatelessWidget {
  const _Line(this.text, this.style);

  final String text;
  final TextStyle style;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: CommentMeasures.problemTop),
    child: Semantics(liveRegion: true, child: Text(text, style: style)),
  );
}

/// One thing known of the task: its name, its value and, where it can
/// be changed, an arrow.
class _Property extends StatelessWidget {
  const _Property(
    this.label, {
    required this.children,
    this.onTap,
    this.chevron = false,
    this.last = false,
  });

  final String label;
  final List<Widget> children;
  final VoidCallback? onTap;
  final bool chevron, last;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final large =
        MediaQuery.textScalerOf(context).scale(1) >= ButtonMeasures.stackFrom;
    final name = Text(
      label,
      style: TaskScreenMeasures.rowLabel.style(palette.mutedForeground),
    );
    final value = Row(
      spacing: TaskScreenMeasures.valueGap,
      children: [
        ...children,
        if (chevron)
          Line(
            LineIcon.chevronDown,
            size: TaskScreenMeasures.chevron,
            color: palette.mutedForeground,
          ),
      ],
    );
    final row = Container(
      constraints: BoxConstraints(
        minHeight:
            TaskScreenMeasures.row + (last ? TaskScreenMeasures.rowsBottom : 0),
      ),
      padding: EdgeInsets.only(
        bottom: last ? TaskScreenMeasures.rowsBottom : 0,
      ),
      decoration: last
          ? BoxDecoration(
              border: Border(bottom: BorderSide(color: palette.border)),
            )
          : null,
      // At large text the value takes the line under its name.
      child: large
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisAlignment: MainAxisAlignment.center,
              children: [name, value],
            )
          : Row(
              children: [
                SizedBox(width: TaskScreenMeasures.label, child: name),
                Expanded(child: value),
              ],
            ),
    );
    return MergeSemantics(
      child: Semantics(
        button: chevron,
        child: InkWell(onTap: onTap, child: row),
      ),
    );
  }
}

class _Section extends StatelessWidget {
  const _Section(this.name, {required this.count, this.action});

  final String name;
  final int count;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Container(
      margin: const EdgeInsets.only(top: TaskScreenMeasures.sectionTop),
      constraints: const BoxConstraints(minHeight: TaskScreenMeasures.section),
      child: Row(
        children: [
          Expanded(
            child: Semantics(
              header: true,
              child: Text.rich(
                TextSpan(
                  text: name,
                  children: [
                    if (count > 0) ...[
                      const WidgetSpan(
                        child: SizedBox(width: TaskScreenMeasures.markGap),
                      ),
                      TextSpan(
                        text: '$count',
                        style: TaskScreenMeasures.count.style(
                          palette.mutedForeground,
                        ),
                      ),
                    ],
                  ],
                ),
                style: TaskScreenMeasures.heading.style(palette.foreground),
              ),
            ),
          ),
          ?action,
        ],
      ),
    );
  }
}

class _Unread extends StatelessWidget {
  const _Unread({required this.moving, required this.onRetry});

  /// Whether the tasks are being moved, which passes.
  final bool moving;

  final Future<void> Function() onRetry;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return Center(
      child: SingleChildScrollView(
        child: Column(
          children: [
            Semantics(
              liveRegion: true,
              child: Notice(moving ? words.tasksMovingAll : words.openUnread),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: NoticeMeasures.padding,
              ),
              child: ChoiceButtons([
                (label: words.retry, primary: false, onPressed: onRetry),
              ]),
            ),
          ],
        ),
      ),
    );
  }
}
