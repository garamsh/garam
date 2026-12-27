import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'devices_port.dart';
import 'pc_words.dart';

/// Asks before [device] is taken away. It answers true where the person
/// says so.
Future<bool> askRemove(BuildContext context, Device device) async {
  final dark = Theme.of(context).brightness == Brightness.dark;
  return await showModalBottomSheet<bool>(
        context: context,
        isScrollControlled: true,
        useSafeArea: true,
        backgroundColor: paletteOf(context).popover,
        barrierColor: Colors.black.withValues(
          alpha: dark ? SheetMeasures.scrimDark : SheetMeasures.scrim,
        ),
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(
            top: Radius.circular(SheetMeasures.radius),
          ),
        ),
        builder: (_) => _RemoveSheet(device),
      ) ??
      false;
}

class _RemoveSheet extends StatelessWidget {
  const _RemoveSheet(this.device);

  final Device device;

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
            Center(
              child: Container(
                width: SheetMeasures.grabWidth,
                height: SheetMeasures.grabHeight,
                margin: const EdgeInsets.only(bottom: SheetMeasures.grabBottom),
                decoration: ShapeDecoration(
                  color: palette.input,
                  shape: const StadiumBorder(),
                ),
              ),
            ),
            Center(
              child: Container(
                width: SheetMeasures.tile,
                height: SheetMeasures.tile,
                decoration: BoxDecoration(
                  color: palette.muted,
                  borderRadius: BorderRadius.circular(SheetMeasures.tileRadius),
                ),
                child: Center(
                  child: Line(
                    device.kind == DeviceKind.phone
                        ? LineIcon.phone
                        : LineIcon.computer,
                    size: SheetMeasures.tileIcon,
                    color: palette.foreground,
                  ),
                ),
              ),
            ),
            const SizedBox(height: SheetMeasures.titleTop),
            Semantics(
              header: true,
              child: Text(
                words.removeAsk(device.name, objectParticle(device.name)),
                textAlign: TextAlign.center,
                style: LinkMeasures.title.style(palette.foreground),
              ),
            ),
            const SizedBox(height: LinkMeasures.lineTop),
            Text(
              words.removeMeans,
              textAlign: TextAlign.center,
              style: LinkMeasures.line.style(palette.mutedForeground),
            ),
            const SizedBox(height: SheetMeasures.buttonsTop),
            Row(
              spacing: SheetMeasures.buttonGap,
              children: [
                Expanded(
                  child: WideButton(
                    label: words.cancel,
                    onPressed: () => Navigator.of(context).pop(false),
                  ),
                ),
                Expanded(
                  child: WideButton(
                    label: words.removeDevice,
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
