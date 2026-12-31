import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../home/hidden_marks.dart';
import '../l10n/app_localizations.dart';

/// Where a send asked under the words above waits, on one line in the
/// look of a work's: a press leads to allowing it.
class SendLineView extends StatelessWidget {
  const SendLineView({super.key, required this.pc, required this.onOpen});

  /// The PC to allow it on, named where this phone cannot.
  final String pc;

  /// Null where this phone cannot allow it.
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final muted = paletteOf(context).mutedForeground;
    // The name is set apart, so that it turns nothing but itself.
    final said = onOpen == null
        ? words.allowSendOn('\u2068${seen(pc)}\u2069')
        : words.sendWaits;
    return Align(
      alignment: Alignment.centerLeft,
      child: Semantics(
        container: true,
        button: onOpen != null,
        onTap: onOpen,
        excludeSemantics: true,
        label: said,
        child: InkWell(
          onTap: onOpen,
          child: Padding(
            padding: const EdgeInsets.only(
              top: ConversationMeasures.gap,
              bottom: WorkMeasures.reachBelow,
            ),
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: WorkMeasures.height),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                spacing: WorkMeasures.gap,
                children: [
                  Line(LineIcon.clock, size: WorkMeasures.icon, color: muted),
                  Flexible(
                    child: Text(said, style: WorkMeasures.text.style(muted)),
                  ),
                  if (onOpen != null)
                    Line(
                      LineIcon.chevronForward,
                      size: WorkMeasures.chevron,
                      color: muted,
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
