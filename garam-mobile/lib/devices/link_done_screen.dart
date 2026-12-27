import 'package:flutter/material.dart';

import '../design/crew.dart';
import '../design/measures.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'link_page.dart';
import 'pc_words.dart';

class LinkDoneScreen extends StatelessWidget {
  const LinkDoneScreen({super.key, required this.pcName});

  final String pcName;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return LinkPage(
      back: false,
      middle: const Padding(
        padding: EdgeInsets.only(bottom: LinkMeasures.crewBottom),
        child: Crew(),
      ),
      title: words.linked(pcName, withParticle(pcName)),
      foot: [
        WideButton(
          label: words.linkBegin,
          primary: true,
          onPressed: () => Navigator.of(context).pop(),
        ),
      ],
    );
  }
}
