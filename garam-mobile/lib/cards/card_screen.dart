import 'package:flutter/material.dart';

import '../cowork/link_sheet.dart';
import '../cowork/page_screen.dart' show openInBrowser;
import '../design/answer_box.dart';
import '../design/ask_heading.dart';
import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/question_card.dart';
import '../design/theme.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart' show Organization;
import '../l10n/app_localizations.dart';
import '../tasks/question_screen.dart';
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

  /// The choice whose answer is on its way.
  int? _pressed;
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
    final words = Words.of(context);
    final palette = paletteOf(context);
    final side = cardSide(context);
    final answered = card.answered;
    final withdrawn = card.state == CardState.withdrawn;
    final known =
        card.kind != CardKind.unknown && card.state != CardState.unknown;
    final open =
        answered == null &&
        known &&
        card.state == CardState.open &&
        card.task == null &&
        card.kind == CardKind.choose;
    // What is said where the card cannot be answered here.
    final note = answered != null || open
        ? null
        : !known
        ? words.cardUpdate
        : withdrawn
        ? words.questionWithdrawn
        : card.state != CardState.open
        ? words.cardGone
        : card.task != null
        ? words.cardOnTask
        : words.cardOnDesktop;
    return ListView(
      padding: EdgeInsets.fromLTRB(
        side,
        QuestionMeasures.top,
        side,
        QuestionMeasures.bottom + MediaQuery.paddingOf(context).bottom,
      ),
      children: [
        QuestionCard(
          card.message,
          under: [if (card.from.isNotEmpty) _from(card.from)],
          options: [
            if (open)
              for (final choice in card.choices)
                (title: choice.title, result: choice.note, warns: false),
          ],
          onPick: _sending
              ? null
              : (index) {
                  _pressed = index;
                  _send(
                    (card) => widget.cards.answer(
                      widget.org,
                      card,
                      card.choices[index].value,
                    ),
                  );
                },
          sending: _sending ? _pressed : null,
          // The chat is the person's own, so nobody is named.
          said: answered == null
              ? null
              : answered.said ??
                    (answered.declined ? words.cardDeclined : words.cardClosed),
          note: note,
          closed: withdrawn,
        ),
        if (open) ...[
          const SizedBox(height: QuestionMeasures.boxTop),
          AnswerBox(
            controller: _words,
            enabled: !_sending,
            onSend: (typed) {
              _pressed = null;
              _send((card) => widget.cards.say(widget.org, card, typed));
            },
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
}
