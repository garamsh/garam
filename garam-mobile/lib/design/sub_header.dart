import 'package:flutter/material.dart';

import 'back_arrow.dart';
import 'measures.dart';
import 'theme.dart';

/// The title row of an opened screen, after the way back.
class SubHeader extends StatelessWidget {
  const SubHeader(this.title, {super.key});

  final String title;

  @override
  Widget build(BuildContext context) => Container(
    constraints: const BoxConstraints(minHeight: ChatHeaderMeasures.minHeight),
    padding: const EdgeInsets.only(left: ChatHeaderMeasures.start),
    child: Row(
      children: [
        const BackArrow(),
        Expanded(
          child: Semantics(
            header: true,
            child: Text(
              title,
              style: SettingsMeasures.title.style(
                paletteOf(context).foreground,
              ),
            ),
          ),
        ),
      ],
    ),
  );
}
