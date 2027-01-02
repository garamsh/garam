import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'selectable_lines.dart';

/// The owner's words, with how far they got until the PC has them.
class OwnerWordsView extends StatelessWidget {
  const OwnerWordsView(
    this.words, {
    super.key,
    required this.onTakeBack,
    required this.onSendAgain,
    required this.onEdit,
    this.gapBelow = true,
  });

  /// False where what follows takes the gap as its own.
  final bool gapBelow;

  final OwnerWords words;
  final VoidCallback onTakeBack;
  final VoidCallback onSendAgain;

  /// Moves refused words back to where they are written.
  final VoidCallback onEdit;

  @override
  Widget build(BuildContext context) {
    final said = Words.of(context);
    final palette = paletteOf(context);
    final (status, action, run) = switch (words.delivery) {
      Delivery.sending => (said.sending, said.takeBack, onTakeBack),
      Delivery.posting => (said.sending, null, null),
      Delivery.held => (said.held, said.takeBack, onTakeBack),
      Delivery.notDelivered => (said.notDelivered, said.sendAgain, onSendAgain),
      Delivery.takenBack => (said.takenBack, null, null),
      Delivery.refused => (
        switch (words.refusal) {
          WordsRefusal.tooLong => said.wordsTooLong,
          WordsRefusal.control => said.wordsControl,
          _ => said.wordsRefused,
        },
        said.commentEdit,
        onEdit,
      ),
      Delivery.received => (null, null, null),
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        LayoutBuilder(
          builder: (context, constraints) => ConstrainedBox(
            constraints: BoxConstraints(
              maxWidth: constraints.maxWidth * ConversationMeasures.bubbleWidth,
            ),
            child: Semantics(
              container: true,
              label: said.me,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: palette.muted,
                  borderRadius: BorderRadius.circular(
                    ConversationMeasures.bubbleRadius,
                  ),
                ),
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: ConversationMeasures.bubbleSide,
                    vertical: ConversationMeasures.bubbleTop,
                  ),
                  child: SelectableLines(
                    child: Text(
                      words.text,
                      style: ConversationMeasures.text.style(
                        palette.foreground,
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
        if (status != null) _Status(status, action: action, onTap: run),
        // A status that is tapped holds this room itself, so that the
        // line and the room are 44 high.
        if (run == null && gapBelow)
          const SizedBox(height: ConversationMeasures.gap),
      ],
    );
  }
}

/// The line under waiting words. Where it can be acted on, the whole line
/// and the room under it are the button.
class _Status extends StatelessWidget {
  const _Status(this.text, {this.action, this.onTap});

  final String text;
  final String? action;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final muted = ConversationMeasures.status.style(palette.mutedForeground);
    return Semantics(
      container: true,
      button: onTap != null,
      excludeSemantics: true,
      label: [text, ?action].join(', '),
      onTap: onTap,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: Padding(
          padding: EdgeInsets.only(
            top: ConversationMeasures.statusTop,
            bottom: onTap == null ? 0 : ConversationMeasures.gap,
          ),
          // At large text the action goes under the line.
          child: SizedBox(
            width: double.infinity,
            child: Wrap(
              alignment: WrapAlignment.end,
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: ConversationMeasures.statusGap,
              children: [
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Line(
                      LineIcon.clock,
                      size: ConversationMeasures.statusIcon,
                      color: palette.mutedForeground,
                    ),
                    const SizedBox(width: ConversationMeasures.statusGap),
                    Flexible(child: Text(text, style: muted)),
                  ],
                ),
                if (action case final action?)
                  Text(
                    action,
                    style: ConversationMeasures.status.style(
                      palette.foreground,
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
