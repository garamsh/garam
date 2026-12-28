import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'device_icon.dart';
import 'devices_port.dart';
import 'sheet.dart';

/// Asks what is added, which the approval then says
/// (specs/remote-devices §6.1). Null where the person turns back.
Future<DeviceKind?> askKind(BuildContext context) =>
    showSheet<DeviceKind>(context, (_) => const _KindSheet());

class _KindSheet extends StatelessWidget {
  const _KindSheet();

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    Widget row(DeviceKind kind, String name, String when) => Semantics(
      container: true,
      button: true,
      child: InkWell(
        onTap: () => Navigator.of(context).pop(kind),
        child: Container(
          constraints: const BoxConstraints(minHeight: SettingsMeasures.rowMin),
          padding: const EdgeInsets.symmetric(
            horizontal: SettingsMeasures.side,
            vertical: SettingsMeasures.rowPad,
          ),
          child: Row(
            spacing: SettingsMeasures.gap,
            children: [
              Line(
                deviceIcon(kind),
                size: DeviceMeasures.icon,
                color: palette.mutedForeground,
              ),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      name,
                      style: SettingsMeasures.name.style(palette.foreground),
                    ),
                    Text(
                      when,
                      style: SettingsMeasures.note.style(
                        palette.mutedForeground,
                      ),
                    ),
                  ],
                ),
              ),
              Line(
                LineIcon.chevronForward,
                size: DeviceMeasures.chevron,
                color: palette.mutedForeground,
              ),
            ],
          ),
        ),
      ),
    );
    return SafeArea(
      top: false,
      child: SingleChildScrollView(
        padding: const EdgeInsets.only(
          top: SheetMeasures.top,
          bottom: SheetMeasures.rowsBottom,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const SheetGrab(),
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: SheetMeasures.side,
              ),
              child: Semantics(
                header: true,
                child: Text(
                  words.addWhat,
                  textAlign: TextAlign.center,
                  style: LinkMeasures.title.style(palette.foreground),
                ),
              ),
            ),
            const SizedBox(height: SheetMeasures.rowsTop),
            row(DeviceKind.phone, words.kindPhone, words.kindPhoneWhen),
            row(DeviceKind.computer, words.kindPc, words.kindPcWhen),
            row(DeviceKind.browser, words.kindBrowser, words.kindBrowserWhen),
          ],
        ),
      ),
    );
  }
}
