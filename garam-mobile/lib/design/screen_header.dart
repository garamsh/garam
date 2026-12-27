import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';

/// The title row of a screen of the bottom menu.
class ScreenHeader extends StatelessWidget {
  const ScreenHeader(this.title, {super.key, this.count, this.action});

  final String title;

  /// How many wait, beside the title.
  final int? count;

  /// A button at the end of the row.
  final Widget? action;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: const BoxConstraints(minHeight: HeaderMeasures.minHeight),
    child: Padding(
      padding: const EdgeInsets.only(
        left: HeaderMeasures.start,
        right: HeaderMeasures.end,
      ),
      child: Row(
        children: [
          Expanded(
            child: Align(
              alignment: Alignment.centerLeft,
              heightFactor: 1,
              child: MediaQuery.withClampedTextScaling(
                maxScaleFactor: HeaderMeasures.maxTextScale,
                child: Semantics(
                  header: true,
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.baseline,
                    textBaseline: TextBaseline.alphabetic,
                    spacing: HomeMeasures.countGap,
                    children: [
                      Flexible(
                        child: Text(
                          title,
                          style: HeaderMeasures.title.style(
                            paletteOf(context).foreground,
                          ),
                        ),
                      ),
                      if (count case final count?)
                        Text(
                          '$count',
                          style: HomeMeasures.count.style(
                            paletteOf(context).warn,
                          ),
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ),
          ?action,
        ],
      ),
    ),
  );
}
