import 'package:flutter/material.dart';

import 'theme.dart';
import 'measures.dart';

/// One line saying why a screen holds nothing.
class Notice extends StatelessWidget {
  const Notice(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(NoticeMeasures.padding),
      child: Text(
        text,
        textAlign: TextAlign.center,
        style: NoticeMeasures.text.style(paletteOf(context).mutedForeground),
      ),
    ),
  );
}
