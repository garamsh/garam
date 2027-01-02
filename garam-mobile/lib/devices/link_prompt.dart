import 'dart:async';

import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'link_port.dart';
import 'my_pcs.dart';

/// Said where no PC is to be seen and this phone may be linked to one,
/// with the way there. Nothing opens until it is pressed.
///
/// It says as much as the account's list does of this phone: an approval
/// key the system gave up, or a new list garam was not heard to take, is
/// told here, since no screen opens by itself to tell it.
class LinkPrompt extends StatefulWidget {
  const LinkPrompt({
    super.key,
    required this.link,
    required this.onOpen,
    required this.onScan,
  });

  final LinkPort link;

  /// Opens the screen that fits where the phone stands, and completes
  /// once it is left.
  final Future<void> Function(StartAsk ask) onOpen;

  /// Opens the camera for the code of a PC that was asked to show it, and
  /// completes once it is left.
  final Future<void> Function(MyPc pc) onScan;

  @override
  State<LinkPrompt> createState() => _LinkPromptState();
}

class _LinkPromptState extends State<LinkPrompt> {
  late final AppLifecycleListener _resumes;
  StartAsk? _seen;
  _Failed? _failed;
  var _busy = false;

  /// Counts the looks, so that the PCs are read again after each.
  var _looks = 0;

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
    if (mounted) setState(() => _looks++);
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
      _failed = null;
    });
    try {
      final ask = await widget.link.startAsk();
      if (!mounted) return;
      setState(() => _seen = ask);
      await widget.onOpen(ask);
      if (mounted) await _look();
    } on RemoteOff {
      if (mounted) setState(() => _failed = _Failed.off);
    } on Exception catch (error) {
      debugPrint('not opened: ${error.runtimeType}');
      if (mounted) setState(() => _failed = _Failed.noAnswer);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final muted = NoticeMeasures.text.style(paletteOf(context).mutedForeground);
    // Each keeps room for the longest it may say, so the button stays
    // where it is as an answer comes.
    Widget room(int shown, List<String> all) => IndexedStack(
      index: shown,
      alignment: Alignment.topCenter,
      children: [
        for (final text in all)
          Text(text, textAlign: TextAlign.center, style: muted),
      ],
    );
    return Padding(
      // Its edges are the rows' of the home.
      padding: const EdgeInsets.symmetric(
        horizontal: HomeMeasures.side,
        vertical: NoticeMeasures.padding,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: HomeMeasures.emptyGap,
        children: [
          room(
            switch (_seen) {
              StartAsk(lostApproval: true) => 1,
              StartAsk(unknown: true) => 2,
              _ => 0,
            },
            [words.linkWhy, words.approvalLost, words.startOverWaits],
          ),
          MyPcs(
            link: widget.link,
            looks: _looks,
            onScan: (pc) async {
              await widget.onScan(pc);
              if (mounted) await _look();
            },
          ),
          WideButton(
            label: words.linkPc,
            primary: true,
            busy: _busy,
            onPressed: () => unawaited(_press()),
          ),
          Semantics(
            liveRegion: true,
            child: room(_failed == null ? 0 : _failed!.index + 1, [
              '',
              words.linkOff,
              words.linkNoAnswer,
            ]),
          ),
        ],
      ),
    );
  }
}

/// Why a press opened nothing, in the order the room under the button
/// lists them after saying nothing.
enum _Failed { off, noAnswer }
