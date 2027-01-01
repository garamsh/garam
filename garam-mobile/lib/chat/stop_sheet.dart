import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../devices/pc_words.dart';
import '../devices/sheet.dart';
import '../l10n/app_localizations.dart';

/// Stops the bot's turn in a chat. Where the chat has workers, which stop
/// with it (ADR-0505), the person is asked first; elsewhere it stops at
/// once.
Future<void> stopTurn(
  BuildContext context, {
  required String botName,
  required bool hasWorkers,
  required Future<void> Function() stop,
}) async {
  if (hasWorkers) {
    final sure = await showSheet<bool>(context, (_) => _StopSheet(botName));
    if (sure != true) return;
  }
  await stop();
}

class _StopSheet extends StatelessWidget {
  const _StopSheet(this.botName);

  final String botName;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return SafeArea(
      top: false,
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(
          SheetMeasures.side,
          SheetMeasures.top,
          SheetMeasures.side,
          SheetMeasures.bottom,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const SheetGrab(),
            Semantics(
              header: true,
              child: Text(
                words.stopAsk(botName, objectParticle(botName)),
                textAlign: TextAlign.center,
                style: LinkMeasures.title.style(palette.foreground),
              ),
            ),
            const SizedBox(height: LinkMeasures.lineTop),
            Text(
              words.stopMeans(botName, subjectParticle(botName)),
              textAlign: TextAlign.center,
              style: LinkMeasures.line.style(palette.mutedForeground),
            ),
            const SizedBox(height: SheetMeasures.buttonsTop),
            Row(
              spacing: SheetMeasures.buttonGap,
              children: [
                Expanded(
                  child: WideButton(
                    label: words.stopKeep,
                    onPressed: () => Navigator.of(context).pop(false),
                  ),
                ),
                Expanded(
                  child: WideButton(
                    label: words.stopBot,
                    fill: palette.danger,
                    edge: palette.danger,
                    ink: palette.background,
                    onPressed: () => Navigator.of(context).pop(true),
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
