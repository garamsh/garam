/// The account's PCs on a phone that is linked to none, each with a way
/// to have it show its code (ADR-0514).
library;

import 'dart:async';

import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/small_button.dart';
import '../design/theme.dart';
import '../home/hidden_marks.dart';
import '../l10n/app_localizations.dart';
import 'link_port.dart';

/// The name of [pc] as it is drawn: what it hides is shown as hidden.
String pcName(Words words, MyPc pc) => switch (seen(pc.name)) {
  '' => words.myPcUnnamed,
  final name => name,
};

class MyPcs extends StatefulWidget {
  const MyPcs({
    super.key,
    required this.link,
    required this.looks,
    required this.onScan,
  });

  final LinkPort link;

  /// They are read again each time it changes.
  final int looks;

  /// Opens the camera for the code of [pc], and completes once it is
  /// left.
  final Future<void> Function(MyPc pc) onScan;

  @override
  State<MyPcs> createState() => _MyPcsState();
}

class _MyPcsState extends State<MyPcs> {
  /// Null until they were read, and where this phone asks none.
  List<MyPc>? _pcs;
  var _read = false;
  var _failed = false;

  /// The PC being asked, and what the last one answered.
  MyPc? _asking;
  (MyPc, AskAnswer?)? _said;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  @override
  void didUpdateWidget(MyPcs old) {
    super.didUpdateWidget(old);
    if (old.looks != widget.looks) unawaited(_load());
  }

  /// A read that fails keeps what was read before.
  Future<void> _load() async {
    try {
      final pcs = await widget.link.pcs();
      if (!mounted) return;
      setState(() {
        _pcs = pcs;
        _read = true;
        _failed = false;
      });
    } on RemoteOff {
      // The button below says so.
      if (mounted) {
        setState(() {
          _pcs = null;
          _read = true;
          _failed = false;
        });
      }
    } on Exception catch (error) {
      debugPrint('PCs unread: ${error.runtimeType}');
      if (mounted) setState(() => _failed = _pcs == null);
    }
  }

  Future<void> _connect(MyPc pc) async {
    setState(() {
      _asking = pc;
      _said = null;
    });
    AskAnswer? answer;
    try {
      answer = await widget.link.ask(pc);
    } on Exception catch (error) {
      debugPrint('not asked: ${error.runtimeType}');
    }
    if (!mounted) return;
    setState(() {
      _asking = null;
      if (answer != AskAnswer.opened) _said = (pc, answer);
    });
    if (answer == AskAnswer.opened) await widget.onScan(pc);
  }

  String _words(Words words, MyPc pc, AskAnswer? answer) => switch (answer) {
    AskAnswer.locked => words.askLocked,
    // A PC outside a list the account has answers no request (ADR-0514
    // decision 11).
    AskAnswer.refused when pc.outside => words.askRefusedUnlisted,
    AskAnswer.refused => words.askRefused,
    AskAnswer.off => words.askOff,
    AskAnswer.limit => words.askLimit,
    AskAnswer.opened || null => words.linkNoAnswer,
  };

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = NoticeMeasures.text.style(palette.mutedForeground);
    final pcs = _pcs;
    if (_read && !_failed && pcs == null) return const SizedBox.shrink();
    // As tall as a row, so that nothing moves as the usual one PC
    // comes.
    Widget line(String text, [Widget? after]) => ConstrainedBox(
      constraints: const BoxConstraints(minHeight: ChatRowMeasures.minHeight),
      child: Row(
        children: [
          Expanded(child: Text(text, style: muted)),
          ?after,
        ],
      ),
    );
    // With the prompt's own gap, as far from the button as groups are
    // from one another.
    return Padding(
      padding: const EdgeInsets.only(bottom: 2 * HomeMeasures.emptyGap),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Semantics(header: true, child: Text(words.myPcs, style: muted)),
          if (_failed)
            line(
              words.myPcsFailed,
              _button(words.retry, () => unawaited(_load())),
            )
          else if (pcs == null)
            line(words.myPcsLooking)
          else if (pcs.isEmpty)
            line(words.myPcsNone)
          else
            for (final pc in pcs) _row(context, pc),
          if (_said case (final pc, final answer))
            Semantics(
              liveRegion: true,
              child: Text(_words(words, pc, answer), style: muted),
            ),
        ],
      ),
    );
  }

  /// A button of a row, as tall as Android asks a press to be.
  Widget _button(String label, VoidCallback onPressed, [String? semantics]) =>
      ConstrainedBox(
        constraints: const BoxConstraints(minHeight: kMinInteractiveDimension),
        child: SmallButton(
          label: label,
          semanticsLabel: semantics,
          onPressed: onPressed,
        ),
      );

  Widget _row(BuildContext context, MyPc pc) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final name = pcName(words, pc);
    final asking = identical(_asking, pc);
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: ChatRowMeasures.minHeight),
      child: Row(
        spacing: ChatRowMeasures.faceGap,
        children: [
          Expanded(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: NoticeMeasures.text.style(palette.foreground),
                ),
                Text(
                  pc.on ? words.myPcOn : words.myPcOff,
                  style: NoticeMeasures.text.style(palette.mutedForeground),
                ),
              ],
            ),
          ),
          if (asking)
            const SizedBox.square(
              dimension: DeviceMeasures.buttonHeight,
              child: Center(child: CircularProgressIndicator.adaptive()),
            )
          else
            // Pressed where it says off too: garam's word may be old.
            _button(words.myPcConnect, () {
              if (_asking == null) unawaited(_connect(pc));
            }, words.myPcConnectNamed(name)),
        ],
      ),
    );
  }
}
