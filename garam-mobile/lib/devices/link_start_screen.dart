import 'dart:async';

import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import '../sign_ins/sessions_screen.dart';
import '../sign_ins/again_screen.dart';
import '../sign_ins/ways_port.dart';
import 'add_pc_page.dart';
import 'devices_port.dart';
import 'link_confirm_screen.dart';
import 'link_done_screen.dart';
import 'link_page.dart';
import 'link_port.dart';
import 'my_pcs.dart';
import 'pc_drawing.dart';
import 'scan_screen.dart';
import 'start_done_screen.dart';
import 'start_over_screen.dart';

/// Where a phone that no device has approved is led: scan the code of a PC
/// or phone, confirm which it is, and wait for it to allow this one too.
class LinkStartScreen extends StatefulWidget {
  const LinkStartScreen({
    super.key,
    required this.link,
    required this.ways,
    required this.devices,
    required this.now,
    this.chosen,
  });

  final LinkPort link;

  /// The PC that was asked to show its code, which the camera opens for at
  /// once. Null where the person finds the code themselves.
  final MyPc? chosen;

  /// Signing in again, which a new list in the place of another takes.
  final WaysPort ways;

  /// Null where no device can be added from here.
  final DevicesPort? devices;
  final DateTime Function() now;

  @override
  State<LinkStartScreen> createState() => _LinkStartScreenState();
}

class _LinkStartScreenState extends State<LinkStartScreen> {
  var _busy = false;
  var _failed = false;

  /// The code read was another PC's than the chosen one.
  var _other = false;

  /// What a new list would find, null until it is looked at.
  StartAsk? _ask;

  @override
  void initState() {
    super.initState();
    if (widget.chosen == null) {
      _look();
    } else {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) unawaited(_scan());
      });
    }
  }

  /// A look that fails leaves the screen without what it would add.
  Future<void> _look() async {
    try {
      final ask = await widget.link.startAsk();
      if (mounted) setState(() => _ask = ask);
    } on Exception catch (error) {
      debugPrint('not looked: ${error.runtimeType}');
    }
  }

  Future<void> _giveUp() async {
    setState(() => _busy = true);
    try {
      await widget.link.giveUp();
      await _look();
    } on Exception catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _scan() async {
    final navigator = Navigator.of(context);
    final code = await navigator.push<String>(
      MaterialPageRoute(
        builder: (context) => ScanScreen(
          scanner: widget.link.scanner,
          aim: switch (widget.chosen) {
            final pc? => Words.of(
              context,
            ).linkAimChosen(pcName(Words.of(context), pc)),
            null => Words.of(context).linkAim,
          },
        ),
      ),
    );
    if (code == null || !mounted) return;
    setState(() {
      _busy = true;
      _failed = _other = false;
    });
    try {
      final ask = await widget.link.read(code, chosen: widget.chosen);
      if (!mounted) return;
      // True where it is linked, false where it failed, and null where
      // the person turned back.
      final linked = await navigator.push<bool>(
        MaterialPageRoute(builder: (_) => LinkConfirmScreen(ask: ask)),
      );
      if (!mounted) return;
      if (linked == true) {
        await navigator.pushReplacement(
          MaterialPageRoute<void>(
            builder: (_) => LinkDoneScreen(name: ask.name),
          ),
        );
        return;
      }
      setState(() => _failed = linked == false);
    } on NotTheChosenPc {
      if (mounted) setState(() => _other = true);
    } on Exception catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      if (mounted) setState(() => _failed = true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  /// A new list, for a person with no device of the old one, and then a
  /// PC in it.
  Future<void> _startOver() async {
    final navigator = Navigator.of(context);
    final begun = await navigator.push<bool>(
      MaterialPageRoute(
        builder: (_) => StartOverScreen(
          link: widget.link,
          signInAgain: (context) => signInOnceMore(context, widget.ways),
        ),
      ),
    );
    if (!mounted) return;
    if (begun != true) return _look();
    final devices = widget.devices;
    final add = await navigator.push<bool>(
      MaterialPageRoute(
        builder: (_) => StartDoneScreen(
          canAdd: devices != null,
          openSessions: () => navigator.push(
            MaterialPageRoute<void>(
              builder: (_) =>
                  SessionsScreen(port: widget.ways, now: widget.now),
            ),
          ),
        ),
      ),
    );
    if (!mounted) return;
    if (add == true && devices != null) {
      await navigator.pushReplacement(
        MaterialPageRoute<void>(
          builder: (_) => AddPcPage(port: devices, now: widget.now),
        ),
      );
    } else {
      navigator.pop();
    }
  }

  Widget _said(String text) => Padding(
    padding: const EdgeInsets.only(top: LinkMeasures.lineTop),
    child: Text(
      text,
      textAlign: TextAlign.center,
      style: LinkMeasures.line.style(paletteOf(context).foreground),
    ),
  );

  Widget _press(String text, VoidCallback press) => LinkWords(
    text,
    onPressed: _busy ? null : press,
    style: LinkMeasures.none.style(paletteOf(context).mutedForeground),
  );

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return LinkPage(
      middle: const PcDrawing(),
      title: switch (widget.chosen) {
        final pc? => words.linkAimChosen(pcName(words, pc)),
        null => words.linkStartTitle,
      },
      lines: [if (widget.chosen == null) words.linkStartWhere],
      // With what can be read, which scrolls at large text.
      below: [
        if (_ask?.lostApproval ?? false) _said(words.approvalLost),
        if (_ask?.unknown ?? false) _said(words.startOverWaits),
      ],
      foot: [
        if (_failed || _other)
          Semantics(
            liveRegion: true,
            child: Text(
              _other ? words.linkNotChosen : words.linkFailed,
              textAlign: TextAlign.center,
              style: LinkMeasures.line.style(paletteOf(context).danger),
            ),
          ),
        WideButton(
          label: words.linkScan,
          primary: true,
          busy: _busy,
          onPressed: _scan,
        ),
        if (_ask?.unknown ?? false) ...[
          _press(words.startOverCheck, _startOver),
          if (_ask!.mayGiveUp) _press(words.giveUp, _giveUp),
        ] else if (widget.chosen == null)
          _press(words.startOverNone, _startOver),
      ],
    );
  }
}
