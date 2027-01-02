import 'package:flutter/material.dart';

import '../design/answer_box.dart';
import '../design/ask_heading.dart';
import '../design/choice_buttons.dart';
import '../design/drawn.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/question_card.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'task_list_screen.dart';
import 'tasks_port.dart';

/// A task's question, opened: who asked, what, the answer and the linked
/// documents.
class QuestionScreen extends StatefulWidget {
  const QuestionScreen({
    super.key,
    required this.tasks,
    required this.task,
    required this.now,
    this.onOpenTask,
  });

  final TasksPort tasks;
  final TaskKey task;
  final DateTime Function() now;

  /// Absent where there is no screen of the task to go to.
  final void Function(BuildContext)? onOpenTask;

  @override
  State<QuestionScreen> createState() => _QuestionScreenState();
}

class _QuestionScreenState extends State<QuestionScreen> {
  late Stream<TaskQuestion> _questions = _read();
  var _reads = 0;

  Stream<TaskQuestion> _read() => widget.tasks.question(widget.task);

  Future<void> _again() async => setState(() {
    _reads++;
    _questions = _read();
  });

  @override
  Widget build(BuildContext context) => Scaffold(
    body: SafeArea(
      bottom: false,
      child: StreamBuilder<TaskQuestion>(
        // A new read starts with nothing of the failed one.
        key: ValueKey(_reads),
        stream: _questions,
        builder: (context, snapshot) {
          final question = snapshot.data;
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              AskHeading(
                asked: switch (question) {
                  final asked? => (
                    name: asked.by.name,
                    look: asked.by.look,
                    state: asked.byState,
                    space: asked.space,
                    at: asked.at,
                  ),
                  null => null,
                },
                now: widget.now,
                onOpen: switch (widget.onOpenTask) {
                  final open? => () => open(context),
                  null => null,
                },
              ),
              if (question != null)
                Expanded(child: _body(context, question))
              else if (snapshot.hasError)
                Expanded(
                  child: _Unread(
                    moving: switch (snapshot.error) {
                      TaskRefused(:final moving) => moving,
                      _ => false,
                    },
                    onRetry: _again,
                  ),
                ),
            ],
          );
        },
      ),
    ),
  );

  Widget _body(BuildContext context, TaskQuestion question) {
    final side = cardSide(context);
    return ListView(
      padding: EdgeInsets.fromLTRB(
        side,
        QuestionMeasures.top,
        side,
        QuestionMeasures.bottom + MediaQuery.paddingOf(context).bottom,
      ),
      children: [
        TaskQuestionCard(
          question,
          // A new question starts with an empty box.
          key: ValueKey(question.id),
          tasks: widget.tasks,
          task: widget.task,
          now: widget.now,
          documents: question.documents,
        ),
      ],
    );
  }
}

/// That the question could not be read, and asking again.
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
              child: Notice(
                moving ? words.tasksMovingAll : words.questionUnread,
              ),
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

/// A task's question as its card, with a box for other words under it
/// while the reader may answer.
class TaskQuestionCard extends StatefulWidget {
  const TaskQuestionCard(
    this.question, {
    super.key,
    required this.tasks,
    required this.task,
    required this.now,
    this.documents = const [],
    this.withdraw,
  });

  final TaskQuestion question;
  final TasksPort tasks;
  final TaskKey task;
  final DateTime Function() now;

  /// The documents named in the card, where the screen lists them nowhere
  /// else.
  final List<String> documents;

  /// Takes the question back, shown under one the reader asked.
  final Widget? withdraw;

  @override
  State<TaskQuestionCard> createState() => _TaskQuestionCardState();
}

class _TaskQuestionCardState extends State<TaskQuestionCard>
    with AutomaticKeepAliveClientMixin {
  final _words = TextEditingController();

  /// A list keeps the words written here while it is scrolled away.
  @override
  bool get wantKeepAlive => _words.text.isNotEmpty || _sending;
  var _sending = false;

  /// The button whose answer is on its way.
  int? _pressed;

  /// What is said under the box where an answer did not go.
  String? _problem;

  @override
  void dispose() {
    _words.dispose();
    super.dispose();
  }

  Future<void> _send({int? button, String? words}) async {
    if (_sending) return;
    setState(() {
      _sending = true;
      _pressed = button;
      _problem = null;
    });
    try {
      await widget.tasks.answer(
        widget.task,
        widget.question.id,
        button: button,
        words: words,
      );
    } on TaskUnsure {
      if (mounted) {
        setState(() => _problem = Words.of(context).answerUnsure);
      }
    } on TaskRefused catch (refused) {
      if (mounted) {
        final said = Words.of(context);
        setState(
          () => _problem = refused.moving
              ? said.tasksMovingRetry
              : said.answerFailed,
        );
      }
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      if (mounted) {
        setState(() => _problem = Words.of(context).answerFailed);
      }
    } finally {
      if (mounted) {
        setState(() {
          _sending = false;
          _pressed = null;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final words = Words.of(context);
    final palette = paletteOf(context);
    final question = widget.question;
    final answered = question.answered;
    final open = answered == null && !question.withdrawn && question.yours;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        QuestionCard(
          question.text,
          under: [
            if (question.outside)
              Text(
                words.questionOutside,
                style: CardMeasures.under.style(palette.cardSecond),
              ),
          ],
          documents: answered == null && !question.withdrawn
              ? widget.documents
              : const [],
          options: [
            if (open)
              for (final button in question.buttons)
                (
                  title: button.label,
                  result: button.note,
                  warns: button.kind == ButtonKind.danger,
                ),
          ],
          onPick: _sending ? null : (index) => _send(button: index),
          sending: _pressed,
          said: answered?.said,
          saidBy: answered == null
              ? null
              : '${answered.by}, '
                    '${taskTime(answered.at, widget.now(), words)}',
          note: question.withdrawn ? words.questionWithdrawn : null,
          closed: question.withdrawn,
        ),
        if (open) ...[
          const SizedBox(height: QuestionMeasures.boxTop),
          AnswerBox(
            controller: _words,
            enabled: !_sending,
            onChanged: updateKeepAlive,
            onSend: (said) => _send(words: said),
          ),
        ],
        if (_problem case final problem?) ...[
          const SizedBox(height: ButtonMeasures.gap),
          Semantics(
            liveRegion: true,
            child: Text(
              problem,
              style: QuestionMeasures.answeredBy.style(palette.danger),
            ),
          ),
        ],
        if (widget.withdraw case final withdraw?
            when answered == null &&
                !question.withdrawn &&
                !question.yours) ...[
          const SizedBox(height: QuestionMeasures.boxTop),
          Align(alignment: AlignmentDirectional.centerStart, child: withdraw),
        ],
      ],
    );
  }
}

/// How far a card stands from the screen's sides.
double cardSide(BuildContext context) =>
    MediaQuery.textScalerOf(context).scale(1) >= ButtonMeasures.stackFrom
    ? CardMeasures.largeSide
    : Places.screenSide;
