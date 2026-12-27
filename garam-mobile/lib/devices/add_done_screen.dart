import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'link_page.dart';
import 'page_tile.dart';
import 'pc_words.dart';

class AddDoneScreen extends StatelessWidget {
  const AddDoneScreen({super.key, required this.pcName});

  final String pcName;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return LinkPage(
      back: false,
      middle: const PageTile(LineIcon.check, iconSize: DeviceMeasures.doneIcon),
      title: words.added(pcName, objectParticle(pcName)),
      lines: [words.addedThen],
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
