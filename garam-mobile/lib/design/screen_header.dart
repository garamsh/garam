import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';

/// The title row of a screen of the bottom menu.
class ScreenHeader extends StatelessWidget {
  const ScreenHeader(this.title, {super.key});

  final String title;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: const BoxConstraints(minHeight: HeaderMeasures.minHeight),
    child: Padding(
      padding: const EdgeInsets.only(
        left: HeaderMeasures.start,
        right: HeaderMeasures.end,
      ),
      child: Align(
        alignment: Alignment.centerLeft,
        heightFactor: 1,
        child: Semantics(
          header: true,
          child: Text(
            title,
            textScaler: MediaQuery.textScalerOf(context)
                .clamp(maxScaleFactor: HeaderMeasures.maxTextScale),
            style: HeaderMeasures.title.style(paletteOf(context).foreground),
          ),
        ),
      ),
    ),
  );
}
