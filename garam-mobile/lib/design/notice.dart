import 'package:flutter/material.dart';

import 'theme.dart';
import 'type.dart';

/// One line saying why a screen holds nothing.
class Notice extends StatelessWidget {
  const Notice(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(24),
      child: Text(
        text,
        textAlign: TextAlign.center,
        style: textStyle(size: 15, color: paletteOf(context).mutedForeground),
      ),
    ),
  );
}
