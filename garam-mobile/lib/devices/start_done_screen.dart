import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'link_page.dart';
import 'pc_drawing.dart';

/// The new list stands, and no PC is in it yet. It pops true where the
/// person goes on to add one now.
class StartDoneScreen extends StatelessWidget {
  const StartDoneScreen({
    super.key,
    required this.canAdd,
    required this.openSessions,
  });

  /// Whether a PC can be added from here.
  final bool canAdd;

  /// Opens where a lost device is signed out.
  final VoidCallback openSessions;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return LinkPage(
      back: false,
      middle: const PcDrawing(),
      title: words.startOverDone,
      lines: [words.startOverThen, words.startOverNewPc],
      below: [
        LinkWords(
          words.startOverLost,
          onPressed: openSessions,
          style: LinkMeasures.line
              .style(paletteOf(context).mutedForeground)
              .copyWith(decoration: TextDecoration.underline),
        ),
      ],
      foot: [
        if (canAdd)
          WideButton(
            label: words.linkScan,
            primary: true,
            onPressed: () => Navigator.of(context).pop(true),
          ),
        LinkWords(
          words.later,
          onPressed: () => Navigator.of(context).pop(false),
          style: LinkMeasures.later.style(paletteOf(context).foreground),
        ),
      ],
    );
  }
}
