import 'package:flutter/material.dart';

import '../auth/lock_gate.dart';
import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';

/// Shows where a link goes, and opens it only when asked to.
Future<void> askToOpen(
  BuildContext context,
  Uri url,
  Future<bool> Function(Uri url) open,
) => showModalBottomSheet<void>(
  context: context,
  isScrollControlled: true,
  showDragHandle: true,
  builder: (_) => _LinkSheet(url, open),
);

class _LinkSheet extends StatefulWidget {
  const _LinkSheet(this.url, this.open);

  final Uri url;
  final Future<bool> Function(Uri url) open;

  @override
  State<_LinkSheet> createState() => _LinkSheetState();
}

class _LinkSheetState extends State<_LinkSheet> {
  var _failed = false;

  /// The address is of the page's words, which the lock drops.
  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (LockShut.of(context)) {
      final route = ModalRoute.of(context)!;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (route.isActive) route.navigator?.removeRoute(route);
      });
    }
  }

  Future<void> _open() async {
    var opened = false;
    try {
      opened = await widget.open(widget.url);
    } on Exception catch (error) {
      // The type alone: the error's words hold the address.
      debugPrint('link not opened: ${error.runtimeType}');
    }
    if (!mounted) return;
    if (opened) {
      Navigator.of(context).pop();
    } else {
      setState(() => _failed = true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return SafeArea(
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(
          PageMeasures.side,
          0,
          PageMeasures.side,
          PageMeasures.side,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          spacing: PageMeasures.gap,
          children: [
            Semantics(
              header: true,
              child: Text(
                words.coworkLinkAsk,
                style: PageMeasures.h3.style(palette.foreground),
              ),
            ),
            // Whole, so that nothing of where it goes is cut off.
            SelectableText(
              '${widget.url}',
              style: PageMeasures.text.style(palette.mutedForeground),
            ),
            if (_failed)
              Semantics(
                liveRegion: true,
                child: Text(
                  words.coworkLinkFailed,
                  style: PageMeasures.byline.style(palette.danger),
                ),
              ),
            ChoiceButtons(tall: true, [
              (
                label: words.close,
                primary: false,
                onPressed: () async => Navigator.of(context).pop(),
              ),
              (label: words.coworkLinkOpen, primary: true, onPressed: _open),
            ]),
          ],
        ),
      ),
    );
  }
}
