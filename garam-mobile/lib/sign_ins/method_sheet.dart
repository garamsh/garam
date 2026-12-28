import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../devices/sheet.dart';
import '../l10n/app_localizations.dart';

/// A question or a word about a way, from the foot. It answers true where
/// [action] is pressed; with [cancels] there is also the way back.
Future<bool> showMethodSheet(
  BuildContext context, {
  required String title,
  required String text,
  required String action,
  bool cancels = true,
  bool danger = false,
}) async {
  final pressed = await showSheet<bool>(context, (context) {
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
                title,
                textAlign: TextAlign.center,
                style: WaysMeasures.sheetTitle.style(palette.foreground),
              ),
            ),
            const SizedBox(height: WaysMeasures.textTop),
            Text(
              text,
              textAlign: TextAlign.center,
              style: WaysMeasures.sheetText.style(palette.mutedForeground),
            ),
            const SizedBox(height: SheetMeasures.buttonsTop),
            Row(
              spacing: SheetMeasures.buttonGap,
              children: [
                if (cancels)
                  Expanded(
                    child: WideButton(
                      label: words.cancel,
                      onPressed: () => Navigator.of(context).pop(false),
                    ),
                  ),
                Expanded(
                  child: WideButton(
                    label: action,
                    primary: !danger,
                    fill: danger ? palette.danger : null,
                    edge: danger ? palette.danger : null,
                    ink: danger ? palette.background : null,
                    onPressed: () => Navigator.of(context).pop(true),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  });
  return pressed ?? false;
}
