import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'bot_heading.dart';

/// A bot's card with its buttons, or what became of the answer.
class EntryCard extends StatelessWidget {
  const EntryCard(
    this.entry, {
    super.key,
    required this.pc,
    required this.host,
    required this.now,
    required this.onOpenChat,
  });

  final Entry entry;
  final PcView pc;
  final HostPort host;
  final DateTime Function() now;
  final VoidCallback? onOpenChat;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final muted = HomeMeasures.why.style(palette.mutedForeground);
    final ios = Theme.of(context).platform == TargetPlatform.iOS;
    final facts = [
      for (final fact in entry.facts)
        [?_labelOf(fact.of), '${fact.name}: ${fact.value}'].join(' · '),
      for (final button in entry.buttons)
        if (button.note case final note?) '${button.label} · $note',
    ];
    return Container(
      margin: const EdgeInsets.fromLTRB(
        HomeMeasures.side,
        HomeMeasures.cardTop,
        HomeMeasures.side,
        HomeMeasures.cardBottom,
      ),
      padding: EdgeInsets.fromLTRB(
        HomeMeasures.cardSide,
        ios ? HomeMeasures.cardPadTopIos : HomeMeasures.cardPadTopAndroid,
        HomeMeasures.cardSide,
        ios ? HomeMeasures.cardPadBottomIos : HomeMeasures.cardPadBottomAndroid,
      ),
      decoration: BoxDecoration(
        color: palette.card,
        border: Border.all(color: palette.border),
        borderRadius: BorderRadius.circular(HomeMeasures.cardRadius),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          BotHeading(
            pc.bots[entry.botId],
            at: entry.at,
            now: now,
            onTap: onOpenChat,
          ),
          const SizedBox(height: HomeMeasures.cardTitleTop),
          Text(
            entry.title ?? entry.text,
            style: HomeMeasures.cardTitle.style(palette.foreground),
          ),
          if (entry.title != null) ...[
            const SizedBox(height: HomeMeasures.whyTop),
            Text(entry.text, style: muted),
          ],
          for (final fact in facts) Text(fact, style: muted),
          ..._foot(context, ios),
        ],
      ),
    );
  }

  String? _labelOf(String? pick) => pick == null
      ? null
      : entry.buttons.where((b) => b.pick == pick).firstOrNull?.label ?? pick;

  List<Widget> _foot(BuildContext context, bool ios) {
    final words = Words.of(context);
    const top = SizedBox(height: HomeMeasures.answerTop);
    if (entry.answered case final answered?) {
      final device = answered.device;
      return [
        top,
        _Answered(
          answered.said,
          _Mark.done,
          device == null ? words.answeredElsewhere : words.answeredOn(device),
        ),
      ];
    }
    if (pc.pending[entry.id] case final pending?) {
      return [
        top,
        _Answered(
          _labelOf(pending.pick)!,
          pending.waiting ? _Mark.waiting : _Mark.sending,
          pending.waiting ? words.held : words.answerSending,
        ),
        if (pending.waiting) ...[
          const SizedBox(height: HomeMeasures.undoTop),
          _Undo(onPressed: () => host.takeBackAnswer(entry.id)),
        ],
      ];
    }
    final digest = entry.digest;
    final kind = entry.kind;
    final answerable =
        entry.here &&
        (kind == EntryKind.choose || kind == EntryKind.contact) &&
        digest != null &&
        entry.buttons.isNotEmpty;
    final choicesTop = SizedBox(
      height: ios ? HomeMeasures.choicesTopIos : HomeMeasures.choicesTopAndroid,
    );
    if (!answerable) return [top, const _AnswerOnPc()];
    return [
      choicesTop,
      ChoiceButtons([
        for (final (index, button) in entry.buttons.indexed)
          (
            label: button.label,
            primary: index == 0,
            onPressed: () => host.answer(entry.id, digest, button.pick),
          ),
      ]),
    ];
  }
}

class _AnswerOnPc extends StatelessWidget {
  const _AnswerOnPc();

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Container(
      constraints: const BoxConstraints(minHeight: HomeMeasures.answerHeight),
      alignment: Alignment.center,
      padding: const EdgeInsets.symmetric(horizontal: HomeMeasures.cardSide),
      decoration: BoxDecoration(
        color: palette.muted,
        borderRadius: BorderRadius.circular(HomeMeasures.answerRadius),
      ),
      child: Text(
        Words.of(context).answerOnPc,
        textAlign: TextAlign.center,
        style: HomeMeasures.answered.style(palette.foreground),
      ),
    );
  }
}

enum _Mark { sending, waiting, done }

class _Answered extends StatelessWidget {
  const _Answered(this.said, this.mark, this.state);

  final String said;
  final _Mark mark;
  final String state;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    return Semantics(
      container: true,
      liveRegion: true,
      child: Container(
        constraints: const BoxConstraints(minHeight: HomeMeasures.answerHeight),
        padding: const EdgeInsets.symmetric(horizontal: HomeMeasures.cardSide),
        decoration: BoxDecoration(
          color: palette.muted,
          borderRadius: BorderRadius.circular(HomeMeasures.answerRadius),
        ),
        alignment: Alignment.centerLeft,
        child: Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: HomeMeasures.answerGap,
          children: [
            Text(said, style: HomeMeasures.answered.style(palette.foreground)),
            Row(
              mainAxisSize: MainAxisSize.min,
              spacing: HomeMeasures.answerIconGap,
              children: [
                if (mark == _Mark.sending)
                  SizedBox.square(
                    dimension: HomeMeasures.answerIcon,
                    child: CircularProgressIndicator(
                      strokeWidth: MenuMeasures.stroke,
                      color: palette.info,
                    ),
                  )
                else
                  Line(
                    mark == _Mark.waiting ? LineIcon.clock : LineIcon.check,
                    size: HomeMeasures.answerIcon,
                    color: muted,
                  ),
                Flexible(
                  child: Text(
                    state,
                    style: HomeMeasures.answerState.style(muted),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _Undo extends StatelessWidget {
  const _Undo({required this.onPressed});

  final Future<void> Function() onPressed;

  @override
  Widget build(BuildContext context) => ChoiceButtons([
    (
      label: Words.of(context).takeBackAnswer,
      primary: false,
      onPressed: onPressed,
    ),
  ]);
}
