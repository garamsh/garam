import 'package:flutter/material.dart';

import '../cowork/link_sheet.dart';
import '../cowork/page_screen.dart' show openInBrowser;
import '../design/answer_box.dart';
import '../design/ask_heading.dart';
import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/theme.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart' show Organization;
import '../l10n/app_localizations.dart';
import '../tasks/question_screen.dart';
import '../tasks/tasks_port.dart';
import 'cards_port.dart';

/// A bot's card, opened: who asked, what, and the answer. Nothing is
/// sent that the person did not press or write.
class CardScreen extends StatefulWidget {
  const CardScreen({
    super.key,
    required this.cards,
    required this.org,
    required this.orgName,
    required this.bot,
    required this.card,
    required this.name,
    required this.now,
    this.look,
    this.onOpenTask,
    this.openUrl = openInBrowser,
  });

  final CardsPort cards;

  /// The organization's slug and name, the bot's GRN and the card's ID.
  final String org, orgName, bot, card;

  /// The bot's name and look, as its row had them.
  final String name;
  final BotLook? look;
  final DateTime Function() now;

  /// Opens a named service's address, once the person said so.
  final Future<bool> Function(Uri url) openUrl;

  /// Goes to the task whose question the card draws.
  final void Function(BuildContext, String task)? onOpenTask;

  @override
  State<CardScreen> createState() => _CardScreenState();
}

class _CardScreenState extends State<CardScreen> {
  final _words = TextEditingController();
  ChatCard? _card;

  /// What the last read failed with, where nothing is read.
  Object? _failed;
  var _sending = false;
  String? _problem;

  @override
  void initState() {
    super.initState();
    _read();
  }

  @override
  void dispose() {
    _words.dispose();
    super.dispose();
  }

  Future<void> _read() async {
    try {
      final card = await widget.cards.read(widget.org, widget.bot, widget.card);
      if (!mounted) return;
      setState(() {
        _card = card;
        _failed = null;
      });
    } on Exception catch (error) {
      if (!mounted) return;
      // A card that is gone is drawn no more; one not read again stays.
      setState(() {
        if (error is CardGone) _card = null;
        _failed = error;
      });
    }
  }

  /// Sends one answer, then reads the card again, so that it is drawn as
  /// it now is.
  Future<void> _send(Future<void> Function(ChatCard) send) async {
    final card = _card;
    if (card == null || _sending) return;
    setState(() {
      _sending = true;
      _problem = null;
    });
    final words = Words.of(context);
    String? problem;
    try {
      await send(card);
    } on CardUnanswered catch (unanswered) {
      problem = unanswered.unsure
          ? words.answerUnsure
          : unanswered.changed
          ? words.cardChanged
          : words.answerFailed;
    }
    await _read();
    if (!mounted) return;
    setState(() {
      _sending = false;
      _problem = problem;
    });
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final card = _card;
    final task = card?.task;
    final open = widget.onOpenTask;
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            AskHeading(
              asked: card == null
                  ? null
                  : (
                      name: widget.name,
                      look: widget.look,
                      state: null,
                      space: Organization(widget.orgName),
                      at: card.at,
                    ),
              now: widget.now,
              onOpen: task == null || open == null
                  ? null
                  : () => open(context, task),
            ),
            Expanded(
              child: card != null
                  ? _body(card)
                  : switch (_failed) {
                      null => const Center(
                        child: CircularProgressIndicator.adaptive(),
                      ),
                      CardGone() => Center(child: Notice(words.cardGone)),
                      _ => _unread(words),
                    },
            ),
          ],
        ),
      ),
    );
  }

  Widget _unread(Words words) => Center(
    child: SingleChildScrollView(
      child: Column(
        children: [
          Semantics(liveRegion: true, child: Notice(words.questionUnread)),
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: NoticeMeasures.padding,
            ),
            child: ChoiceButtons([
              (label: words.retry, primary: false, onPressed: _read),
            ]),
          ),
        ],
      ),
    ),
  );

  Widget _body(ChatCard card) {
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
            card.message,
            style: QuestionMeasures.text.style(palette.foreground),
          ),
        ),
        if (card.from.isEmpty)
          const SizedBox(height: QuestionMeasures.answerTop)
        else ...[
          _from(card.from),
          const SizedBox(height: QuestionMeasures.sourceBottom),
        ],
        ..._answer(card),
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
      ],
    );
  }

  /// The services the card's content came from, each by its name.
  Widget _from(List<CardSource> sources) {
    final muted = paletteOf(context).mutedForeground;
    final style = QuestionMeasures.outside.style(muted);
    Widget tall(Widget child) => ConstrainedBox(
      constraints: const BoxConstraints(
        minHeight: QuestionMeasures.sourceHeight,
      ),
      child: Align(widthFactor: 1, heightFactor: 1, child: child),
    );
    return Wrap(
      spacing: QuestionMeasures.sourceGap,
      children: [
        tall(Text(Words.of(context).cardFrom, style: style)),
        for (final source in sources)
          if (source.url case final url?)
            Semantics(
              link: true,
              child: InkWell(
                onTap: () => askToOpen(context, url, widget.openUrl),
                child: tall(
                  Text(
                    source.name,
                    style: style.copyWith(
                      decoration: TextDecoration.underline,
                      decorationColor: muted,
                    ),
                  ),
                ),
              ),
            )
          else
            tall(Text(source.name, style: style)),
      ],
    );
  }

  /// The buttons and the box of an open card a phone answers; else what
  /// became of it, or where it is answered.
  List<Widget> _answer(ChatCard card) {
    final words = Words.of(context);
    Widget said(String text) => Semantics(
      liveRegion: true,
      child: Text(
        text,
        style: QuestionMeasures.outside.style(
          paletteOf(context).mutedForeground,
        ),
      ),
    );
    if (card.answered case final answered?) {
      return [
        QuestionAnswered(
          TaskAnswered(
            said:
                answered.said ??
                (answered.declined ? words.cardDeclined : words.cardClosed),
            // The chat is the person's own.
            by: words.cardMe,
            at: answered.at,
          ),
          now: widget.now,
        ),
      ];
    }
    if (card.kind == CardKind.unknown || card.state == CardState.unknown) {
      return [said(words.cardUpdate)];
    }
    if (card.state == CardState.withdrawn) {
      return [said(words.questionWithdrawn)];
    }
    if (card.state != CardState.open) return [said(words.cardGone)];
    if (card.task != null) return [said(words.cardOnTask)];
    if (card.kind != CardKind.choose) return [said(words.cardOnDesktop)];
    return [
      if (card.choices.isNotEmpty) ...[
        ChoiceButtons(
          [
            for (final (index, choice) in card.choices.indexed)
              (
                label: choice.title,
                primary: index == 0,
                onPressed: _sending
                    ? null
                    : () => _send(
                        (card) =>
                            widget.cards.answer(widget.org, card, choice.value),
                      ),
              ),
          ],
          notes: {
            for (final (index, choice) in card.choices.indexed)
              index: ?choice.note,
          },
          stack:
              card.choices.length > 2 ||
              card.choices.any(
                (choice) =>
                    choice.title.characters.length > ButtonMeasures.shortChoice,
              ),
        ),
        const SizedBox(height: ButtonMeasures.gap),
      ],
      AnswerBox(
        controller: _words,
        enabled: !_sending,
        onSend: (typed) =>
            _send((card) => widget.cards.say(widget.org, card, typed)),
      ),
    ];
  }
}
