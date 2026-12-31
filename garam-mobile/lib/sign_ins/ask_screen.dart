import 'package:flutter/material.dart';

import '../auth/form_page.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'method_words.dart';
import 'ways_port.dart';

/// The question before a provider's account is connected. It pops true
/// where the person says yes.
class AskScreen extends StatelessWidget {
  const AskScreen({super.key, required this.nickname, required this.proven});

  final String nickname;
  final ProvenWay proven;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final way = methodName(words, proven.way.name);
    return FormPage(
      title: words.connectAsk(nickname, way),
      children: [
        Padding(
          padding: const EdgeInsets.only(top: WaysMeasures.askTop),
          child: Text(switch (proven.name) {
            final name? => words.connectWhose(name, way),
            null => words.connectThen(way),
          }, style: CodeMeasures.sent.style(palette.mutedForeground)),
        ),
        const SizedBox(height: FormMeasures.buttonTop),
        WideButton(
          label: words.connect,
          primary: true,
          onPressed: () => Navigator.of(context).pop(true),
        ),
        const SizedBox(height: CodeMeasures.secondTop),
        WideButton(
          label: words.connectDecline,
          onPressed: () => Navigator.of(context).pop(false),
        ),
      ],
    );
  }
}
