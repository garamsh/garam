import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../l10n/app_localizations.dart';
import 'link_page.dart';

/// The approval ran out. It answers true where the person starts again.
class AddLateScreen extends StatelessWidget {
  const AddLateScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return LinkPage(
      middle: const SizedBox.shrink(),
      title: words.lateTitle,
      lines: [words.lateThen],
      foot: [
        ChoiceButtons(tall: true, gap: LinkMeasures.footGap, [
          (
            label: words.close,
            primary: false,
            onPressed: () async => Navigator.of(context).pop(),
          ),
          (
            label: words.startAgain,
            primary: true,
            onPressed: () async => Navigator.of(context).pop(true),
          ),
        ]),
      ],
    );
  }
}
