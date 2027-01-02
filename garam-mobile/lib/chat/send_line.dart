import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../home/hidden_marks.dart';
import '../l10n/app_localizations.dart';

/// A send asked under the words above that waits to be allowed, asked
/// as Home asks it: a press leads to allowing it.
class SendLineView extends StatelessWidget {
  const SendLineView({
    super.key,
    required this.pc,
    required this.onOpen,
    required this.gapAbove,
    this.lift = 0,
  });

  /// The PC to answer on, named where this phone cannot.
  final String pc;

  /// Null where this phone cannot allow it.
  final VoidCallback? onOpen;

  /// The room over it, which is no part of what is pressed.
  final double gapAbove;

  /// How far over the middle of what is pressed the line is drawn,
  /// where the line of a work above reaches into its place.
  final double lift;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final asked = words.sendQuestion;
    // The name is set apart, so that it turns nothing but itself.
    final where = onOpen == null
        ? words.answerOn('\u2068${seen(pc)}\u2069')
        : null;
    // The height of the first line, on which the mark is centred.
    final first =
        MediaQuery.textScalerOf(context).scale(SendLineMeasures.text.size) *
        SendLineMeasures.text.height;
    return Padding(
      padding: EdgeInsets.only(
        top: gapAbove + lift,
        bottom: ConversationMeasures.gap - lift,
      ),
      child: Align(
        alignment: Alignment.centerLeft,
        child: Semantics(
          container: true,
          button: onOpen != null,
          onTap: onOpen,
          excludeSemantics: true,
          label: [asked, ?where].join(', '),
          child: InkWell(
            onTap: onOpen,
            child: Transform.translate(
              offset: Offset(0, -lift),
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  minHeight: SendLineMeasures.height,
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: where == null
                      ? CrossAxisAlignment.center
                      : CrossAxisAlignment.start,
                  spacing: SendLineMeasures.gap,
                  children: [
                    SizedBox(
                      height: where == null ? SendLineMeasures.icon : first,
                      child: Center(
                        widthFactor: 1,
                        child: Line(
                          LineIcon.question,
                          size: SendLineMeasures.icon,
                          color: palette.warn,
                        ),
                      ),
                    ),
                    Flexible(
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            asked,
                            style: SendLineMeasures.text.style(
                              palette.foreground,
                            ),
                          ),
                          if (where != null)
                            Text(
                              where,
                              style: SendLineMeasures.under.style(
                                palette.mutedForeground,
                              ),
                            ),
                        ],
                      ),
                    ),
                    if (onOpen != null)
                      Line(
                        LineIcon.chevronForward,
                        size: SendLineMeasures.chevron,
                        color: palette.mutedForeground,
                      ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
