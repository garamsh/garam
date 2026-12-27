import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../design/icons.dart';
import '../l10n/app_localizations.dart';
import '../design/measures.dart';
import 'devices_port.dart';
import 'link_page.dart';
import 'page_tile.dart';
import 'pc_words.dart';

/// What allowing a new PC gives it, before this phone signs for it. It
/// answers true once allowed, false where that failed and null where the
/// person turned back.
class AddConfirmScreen extends StatelessWidget {
  const AddConfirmScreen({super.key, required this.ask});

  final AddAsk ask;

  Future<void> _allow(BuildContext context) async {
    final route = ModalRoute.of(context);
    final navigator = Navigator.of(context);
    var allowed = true;
    try {
      // Turned back from the phone's own check: the screen still asks.
      if (!await ask.allow()) return;
    } on Exception catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      allowed = false;
    }
    if (route == null || !route.isCurrent) return;
    navigator.pop(allowed);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return LinkPage(
      middle: const PageTile(LineIcon.computer),
      title: words.addAsk(ask.pcName, objectParticle(ask.pcName)),
      lines: [words.addGives, words.addUnasked],
      foot: [
        ChoiceButtons(tall: true, gap: LinkMeasures.footGap, [
          (
            label: words.cancel,
            primary: false,
            onPressed: () async => Navigator.of(context).pop(),
          ),
          (
            label: words.allowPc,
            primary: true,
            onPressed: () => _allow(context),
          ),
        ]),
      ],
    );
  }
}
