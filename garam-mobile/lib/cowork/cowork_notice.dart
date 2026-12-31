import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../l10n/app_localizations.dart';
import 'cowork_port.dart';
import 'cowork_rows.dart';
import 'cowork_words.dart';

/// Over what was read before, that it could not be read again.
class CoworkStale extends StatelessWidget {
  const CoworkStale(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) =>
      Semantics(liveRegion: true, child: CoworkFootnote(text));
}

/// Why nothing is shown, and asking again where that can help.
class CoworkNotice extends StatelessWidget {
  const CoworkNotice(this.why, {super.key, required this.onRetry});

  final CoworkWhy why;
  final Future<void> Function() onRetry;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return Center(
      child: SingleChildScrollView(
        child: Column(
          children: [
            Notice(whyNot(why, words)),
            if (canRetry(why))
              Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: NoticeMeasures.padding,
                ),
                child: ChoiceButtons([
                  (label: words.retry, primary: false, onPressed: onRetry),
                ]),
              ),
          ],
        ),
      ),
    );
  }
}
