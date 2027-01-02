import 'dart:async';

import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'link_port.dart';

/// Said where no PC is to be seen and this phone may be linked to one,
/// with the way there. Nothing opens until it is pressed.
///
/// It says as much as the account's list does of this phone: an approval
/// key the system gave up, or a new list garam was not heard to take, is
/// told here, since no screen opens by itself to tell it.
class LinkPrompt extends StatefulWidget {
  const LinkPrompt({super.key, required this.link, required this.onOpen});

  final LinkPort link;

  /// Opens the screen that fits where the phone stands, and completes
  /// once it is left.
  final Future<void> Function(StartAsk ask) onOpen;

  @override
  State<LinkPrompt> createState() => _LinkPromptState();
}

class _LinkPromptState extends State<LinkPrompt> {
  late final AppLifecycleListener _resumes;
  StartAsk? _seen;
  String Function(Words)? _why;
  var _busy = false;

  @override
  void initState() {
    super.initState();
    _resumes = AppLifecycleListener(onResume: () => unawaited(_look()));
    unawaited(_look());
  }

  @override
  void dispose() {
    _resumes.dispose();
    super.dispose();
  }

  /// A look nobody asked for says nothing where it fails.
  Future<void> _look() async {
    try {
      final ask = await widget.link.startAsk();
      if (mounted) setState(() => _seen = ask);
    } on Exception catch (error) {
      debugPrint('not looked: ${error.runtimeType}');
    }
  }

  Future<void> _press() async {
    setState(() {
      _busy = true;
      _why = null;
    });
    try {
      final ask = await widget.link.startAsk();
      if (!mounted) return;
      setState(() => _seen = ask);
      await widget.onOpen(ask);
      if (mounted) await _look();
    } on RemoteOff {
      if (mounted) setState(() => _why = (words) => words.linkOff);
    } on Exception catch (error) {
      debugPrint('not opened: ${error.runtimeType}');
      if (mounted) setState(() => _why = (words) => words.linkNoAnswer);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final muted = NoticeMeasures.text.style(paletteOf(context).mutedForeground);
    final says = switch (_seen) {
      StartAsk(lostApproval: true) => words.approvalLost,
      StartAsk(unknown: true) => words.startOverWaits,
      _ => words.linkWhy,
    };
    return Padding(
      padding: const EdgeInsets.all(NoticeMeasures.padding),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: HomeMeasures.emptyGap,
        children: [
          Text(says, textAlign: TextAlign.center, style: muted),
          WideButton(
            label: words.linkPc,
            primary: true,
            busy: _busy,
            onPressed: () => unawaited(_press()),
          ),
          if (_why case final why?)
            Semantics(
              liveRegion: true,
              child: Text(
                why(words),
                textAlign: TextAlign.center,
                style: muted,
              ),
            ),
        ],
      ),
    );
  }
}
