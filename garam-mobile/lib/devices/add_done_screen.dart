import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'devices_port.dart';
import 'link_page.dart';
import 'page_tile.dart';
import 'pc_words.dart';

class AddDoneScreen extends StatelessWidget {
  const AddDoneScreen({super.key, required this.kind, required this.name});

  final DeviceKind kind;
  final String name;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return LinkPage(
      back: false,
      middle: const PageTile(LineIcon.check, iconSize: DeviceMeasures.doneIcon),
      title: kind == DeviceKind.browser
          ? words.addedBrowser
          : words.added(name, objectParticle(name)),
      lines: [
        switch (kind) {
          DeviceKind.browser => words.addedBrowserThen,
          DeviceKind.phone => words.addedThenPhone,
          DeviceKind.computer => words.addedThen,
        },
      ],
      foot: [
        WideButton(
          label: words.confirmed,
          primary: true,
          onPressed: () => Navigator.of(context).pop(),
        ),
      ],
    );
  }
}
