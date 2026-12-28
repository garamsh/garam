import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'link_page.dart';

/// Why an approval stopped. It answers true where the person starts again,
/// which [again] offers.
class AddStopScreen extends StatelessWidget {
  const AddStopScreen({
    super.key,
    required this.title,
    required this.then,
    this.again = true,
  });

  final String title;

  /// What to do now.
  final String then;
  final bool again;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return LinkPage(
      middle: const SizedBox.shrink(),
      title: title,
      lines: [then],
      foot: [
        if (again)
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
          ])
        else
          WideButton(
            label: words.close,
            onPressed: () => Navigator.of(context).pop(),
          ),
      ],
    );
  }
}
