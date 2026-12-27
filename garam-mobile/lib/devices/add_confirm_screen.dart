import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../l10n/app_localizations.dart';
import '../design/measures.dart';
import 'device_icon.dart';
import 'devices_port.dart';
import 'link_page.dart';
import 'page_tile.dart';
import 'pc_words.dart';

/// What allowing a new device gives it, before this phone signs for it. It
/// answers true once allowed, false where that failed, [AddTimedOut] where
/// the time was over, the [ResultUnknown] where which of the two is not
/// read and null where the person turned back.
class AddConfirmScreen extends StatefulWidget {
  const AddConfirmScreen({super.key, required this.ask});

  final AddAsk ask;

  @override
  State<AddConfirmScreen> createState() => _AddConfirmScreenState();
}

class _AddConfirmScreenState extends State<AddConfirmScreen> {
  /// While it is allowed there is no way back: it may be given already.
  var _busy = false;

  Future<void> _allow() async {
    if (_busy) return;
    setState(() => _busy = true);
    final route = ModalRoute.of(context);
    final navigator = Navigator.of(context);
    Object allowed = true;
    try {
      // Turned back from the phone's own check: the screen still asks.
      if (!await widget.ask.allow()) {
        if (mounted) setState(() => _busy = false);
        return;
      }
    } on AddTimedOut catch (late) {
      allowed = late;
    } on ResultUnknown catch (unknown) {
      allowed = unknown;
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
    final ask = widget.ask;
    return PopScope(
      canPop: !_busy,
      child: LinkPage(
        middle: PageTile(deviceIcon(ask.kind)),
        title: ask.kind == DeviceKind.browser
            ? words.addAskBrowser
            : words.addAsk(ask.name, objectParticle(ask.name)),
        // A browser is named in a line of its own, as what it calls itself
        // is nothing the owner chose.
        named: ask.kind == DeviceKind.browser ? ask.name : null,
        lines: [
          switch (ask.kind) {
            DeviceKind.browser => words.addViewerBrowser,
            DeviceKind.phone => words.addViewerPhone,
            DeviceKind.computer =>
              ask.hostsBots ? words.addBotPc : words.addViewerPc,
          },
          if (ask.kind == DeviceKind.browser)
            words.addGivesBrowser
          else
            ask.seesChats ? words.addGives : words.addGivesHost,
          words.addUnasked,
        ],
        foot: [
          ChoiceButtons(tall: true, gap: LinkMeasures.footGap, [
            (
              label: words.cancel,
              primary: false,
              onPressed: () async {
                if (!_busy) Navigator.of(context).pop();
              },
            ),
            (label: words.allowPc, primary: true, onPressed: _allow),
          ]),
        ],
      ),
    );
  }
}
