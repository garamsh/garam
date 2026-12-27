import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'link_page.dart';
import 'link_port.dart';
import 'pc_words.dart';

/// Which PC the code was, before this phone links to it. It answers true
/// once linked, false where the PC did not allow it and null where the
/// person turned back.
class LinkConfirmScreen extends StatelessWidget {
  const LinkConfirmScreen({super.key, required this.ask});

  final LinkAsk ask;

  Future<void> _connect(BuildContext context) async {
    final route = ModalRoute.of(context);
    final navigator = Navigator.of(context);
    var linked = true;
    try {
      await ask.connect();
    } on Exception catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      linked = false;
    }
    // Turned back while the PC was waited for.
    if (route == null || !route.isCurrent) return;
    navigator.pop(linked);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return LinkPage(
      middle: Container(
        width: LinkMeasures.tile,
        height: LinkMeasures.tile,
        margin: const EdgeInsets.only(bottom: LinkMeasures.tileBottom),
        decoration: BoxDecoration(
          color: palette.muted,
          borderRadius: BorderRadius.circular(LinkMeasures.tileRadius),
        ),
        child: Center(
          child: Line(
            LineIcon.computer,
            size: LinkMeasures.tileIcon,
            color: palette.foreground,
          ),
        ),
      ),
      title: words.linkAsk(ask.pcName, withParticle(ask.pcName)),
      lines: [words.linkAllowOnPc],
      foot: [
        ChoiceButtons(tall: true, gap: LinkMeasures.footGap, [
          (
            label: words.cancel,
            primary: false,
            onPressed: () async => Navigator.of(context).pop(),
          ),
          (
            label: words.linkConnect,
            primary: true,
            onPressed: () => _connect(context),
          ),
        ]),
      ],
    );
  }
}
