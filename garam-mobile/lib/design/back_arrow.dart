import 'package:flutter/material.dart';

import '../l10n/app_localizations.dart';
import 'icons.dart';
import 'measures.dart';
import 'theme.dart';

/// The way back at the start of an opened screen, as the platform draws
/// it.
class BackArrow extends StatelessWidget {
  const BackArrow({super.key});

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    button: true,
    label: Words.of(context).back,
    child: InkResponse(
      onTap: () => Navigator.of(context).maybePop(),
      child: SizedBox.square(
        dimension: ChatHeaderMeasures.button,
        child: Center(
          child: Line(
            Theme.of(context).platform == TargetPlatform.iOS
                ? LineIcon.chevronBack
                : LineIcon.arrowBack,
            size: ChatHeaderMeasures.icon,
            color: paletteOf(context).foreground,
          ),
        ),
      ),
    ),
  );
}
