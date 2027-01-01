import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../chat/space_mark.dart';
import '../design/back_arrow.dart';
import '../design/bot_avatar.dart';
import '../design/choice_buttons.dart';
import '../design/head_button.dart';
import '../design/icons.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/theme.dart';
import '../host/host_port.dart' show Organization;
import '../l10n/app_localizations.dart';
import 'task_list_screen.dart';
import 'tasks_port.dart';

/// The longest words an answer takes, as garam bounds it.
const answerLimit = 2000;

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
              _Heading(
                question,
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
    final words = Words.of(context);
    final palette = paletteOf(context);
    return ListView(
      padding: EdgeInsets.fromLTRB(
        QuestionMeasures.side,
        QuestionMeasures.top,
        QuestionMeasures.side,
        QuestionMeasures.bottom + MediaQuery.paddingOf(context).bottom,
      ),
      children: [
        Semantics(
          header: true,
          child: Text(
            question.text,
            style: QuestionMeasures.text.style(palette.foreground),
          ),
        ),
        if (question.outside) ...[
          const SizedBox(height: QuestionMeasures.outsideTop),
          Text(
            words.questionOutside,
            style: QuestionMeasures.outside.style(palette.mutedForeground),
          ),
        ],
        const SizedBox(height: QuestionMeasures.answerTop),
        if (question.answered case final answered?)
          QuestionAnswered(answered, now: widget.now)
        else if (question.withdrawn)
          Semantics(
            liveRegion: true,
            child: Text(
              words.questionWithdrawn,
              style: QuestionMeasures.answered.style(palette.mutedForeground),
            ),
          )
        else if (question.yours)
          // A new question starts with an empty box.
          QuestionAnswer(
            question,
            key: ValueKey(question.id),
            tasks: widget.tasks,
            task: widget.task,
          ),
        if (question.documents.isNotEmpty) ...[
          const SizedBox(height: QuestionMeasures.documentsTop),
          for (final title in question.documents) _Document(title),
          Divider(height: 1, thickness: 1, color: palette.border),
        ],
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

class _Heading extends StatelessWidget {
  const _Heading(this.question, {required this.now, required this.onOpen});

  final VoidCallback? onOpen;

  /// Null until the port has answered.
  final TaskQuestion? question;
  final DateTime Function() now;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final question = this.question;
    final scaler = MediaQuery.textScalerOf(context)
        .clamp(maxScaleFactor: ChatHeaderMeasures.maxTextScale);
    return Container(
      constraints: const BoxConstraints(
        minHeight: ChatHeaderMeasures.minHeight,
      ),
      padding: const EdgeInsets.only(
        left: ChatHeaderMeasures.start,
        right: ChatHeaderMeasures.end,
      ),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: palette.border)),
      ),
      child: Row(
        children: [
          const BackArrow(),
          if (question != null) ...[
            switch (question.by.look) {
              final look? => BotAvatar(
                look: look,
                state: question.byState,
                size: ChatHeaderMeasures.face,
              ),
              null => InitialAvatar(
                question.by.name,
                size: ChatHeaderMeasures.face,
              ),
            },
            const SizedBox(width: ChatHeaderMeasures.faceGap),
            Expanded(
              child: MergeSemantics(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text.rich(
                      TextSpan(
                        text: question.by.name,
                        children: [
                          const WidgetSpan(
                            child: SizedBox(width: QuestionMeasures.timeGap),
                          ),
                          TextSpan(
                            text: taskTime(question.at, now(), words),
                            style: QuestionMeasures.time.style(muted),
                          ),
                        ],
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      textScaler: scaler,
                      style: ChatHeaderMeasures.name.style(palette.foreground),
                    ),
                    Row(
                      spacing: ChatRowMeasures.markGap,
                      children: [
                        SpaceMark(question.space),
                        if (question.space case Organization(:final name))
                          Expanded(
                            child: Text(
                              name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              textScaler: scaler,
                              style: ChatHeaderMeasures.second.style(muted),
                            ),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          ] else
            const Spacer(),
          if (onOpen case final open?) ...[
            const SizedBox(width: CommentMeasures.openGap),
            HeadButton(
              Words.of(context).openTaskButton,
              onPressed: open,
              scaler: scaler,
            ),
            const SizedBox(width: CommentMeasures.openEnd),
          ],
        ],
      ),
    );
  }
}

/// The buttons a question came with, and a box for other words.
class QuestionAnswer extends StatefulWidget {
  const QuestionAnswer(
    this.question, {
    super.key,
    required this.tasks,
    required this.task,
  });

  final TaskQuestion question;
  final TasksPort tasks;
  final TaskKey task;

  @override
  State<QuestionAnswer> createState() => _QuestionAnswerState();
}

class _QuestionAnswerState extends State<QuestionAnswer>
    with AutomaticKeepAliveClientMixin {
  final _words = TextEditingController();

  /// A list keeps the words written here while it is scrolled away.
  @override
  bool get wantKeepAlive => _words.text.isNotEmpty || _sending;
  var _sending = false;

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
      if (mounted) setState(() => _sending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final words = Words.of(context);
    final palette = paletteOf(context);
    final border = OutlineInputBorder(
      borderRadius: BorderRadius.circular(QuestionMeasures.boxRadius),
      borderSide: BorderSide(color: palette.input),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: ButtonMeasures.gap,
      children: [
        if (widget.question.buttons.isNotEmpty)
          ChoiceButtons(
            [
              for (final (index, button) in widget.question.buttons.indexed)
                (
                  label: button.label,
                  primary: button.kind == ButtonKind.primary,
                  onPressed: _sending ? null : () => _send(button: index),
                ),
            ],
            warned: {
              for (final (index, button) in widget.question.buttons.indexed)
                if (button.kind == ButtonKind.danger) index,
            },
          ),
        for (final button in widget.question.buttons)
          if (button.note case final note?)
            Text(
              '${button.label} · $note',
              style: QuestionMeasures.answeredBy.style(palette.mutedForeground),
            ),
        ConstrainedBox(
          constraints: const BoxConstraints(minHeight: QuestionMeasures.boxMin),
          child: TextField(
            controller: _words,
            enabled: !_sending,
            onChanged: (_) => updateKeepAlive(),
            minLines: 1,
            maxLines: 6,
            textInputAction: TextInputAction.send,
            inputFormatters: [LengthLimitingTextInputFormatter(answerLimit)],
            // Not onSubmitted alone, which would close the keyboard on an
            // empty box.
            onEditingComplete: () {
              final said = _words.text.trim();
              if (said.isNotEmpty) _send(words: said);
            },
            style: QuestionMeasures.box.style(palette.foreground),
            decoration: InputDecoration(
              hintText: words.answerDifferently,
              hintStyle: QuestionMeasures.box.style(palette.mutedForeground),
              isDense: true,
              contentPadding: const EdgeInsets.symmetric(
                horizontal: QuestionMeasures.boxSide,
                vertical: QuestionMeasures.boxPadding,
              ),
              enabledBorder: border,
              disabledBorder: border,
              focusedBorder: border.copyWith(
                borderSide: BorderSide(color: palette.ring, width: 2),
              ),
            ),
          ),
        ),
        if (_problem case final problem?)
          Semantics(
            liveRegion: true,
            child: Text(
              problem,
              style: QuestionMeasures.answeredBy.style(palette.danger),
            ),
          ),
      ],
    );
  }
}

class QuestionAnswered extends StatelessWidget {
  const QuestionAnswered(this.answered, {super.key, required this.now});

  final TaskAnswered answered;
  final DateTime Function() now;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Semantics(
      container: true,
      liveRegion: true,
      child: Row(
        children: [
          Line(
            LineIcon.check,
            size: QuestionMeasures.answeredIcon,
            color: palette.ok,
          ),
          const SizedBox(width: QuestionMeasures.answeredGap),
          Expanded(
            child: Wrap(
              spacing: QuestionMeasures.answeredGap,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(
                  answered.said,
                  style: QuestionMeasures.answered.style(palette.foreground),
                ),
                Text(
                  '${answered.by}, ${taskTime(answered.at, now(), words)}',
                  style: QuestionMeasures.answeredBy.style(
                    palette.mutedForeground,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _Document extends StatelessWidget {
  const _Document(this.title);

  final String title;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Container(
      constraints: const BoxConstraints(minHeight: QuestionMeasures.document),
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: palette.border)),
      ),
      child: Row(
        children: [
          Line(
            LineIcon.document,
            size: QuestionMeasures.documentIcon,
            color: palette.mutedForeground,
          ),
          const SizedBox(width: QuestionMeasures.documentGap),
          Expanded(
            child: Text(
              title,
              style: QuestionMeasures.documentTitle.style(palette.foreground),
            ),
          ),
        ],
      ),
    );
  }
}
