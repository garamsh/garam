import 'package:flutter/material.dart';

import 'theme.dart';
import 'type.dart';

/// The title row of a screen of the bottom menu.
class ScreenHeader extends StatelessWidget {
  const ScreenHeader(this.title, {super.key});

  final String title;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: const BoxConstraints(minHeight: 60),
    child: Padding(
      padding: const EdgeInsets.fromLTRB(16, 0, 8, 0),
      child: Align(
        alignment: Alignment.centerLeft,
        heightFactor: 1,
        child: Semantics(
          header: true,
          child: Text(
            title,
            textScaler: MediaQuery.textScalerOf(context)
                .clamp(maxScaleFactor: 1.6),
            style: textStyle(
              size: 27,
              weight: 700,
              height: 1,
              letterSpacing: -0.02,
              color: paletteOf(context).foreground,
            ),
          ),
        ),
      ),
    ),
  );
}
