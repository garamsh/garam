import 'dart:async';

import 'package:flutter/material.dart';

import '../design/choice_buttons.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'lock_port.dart';

enum _Gate { checking, noScreenLock, locked, open }

/// Keeps [child] out of the system's list of apps while it is up, lock on
/// or off: what is typed into it is a secret of its own.
class Concealed extends StatefulWidget {
  const Concealed({super.key, required this.child});

  final Widget child;

  @override
  State<Concealed> createState() => _ConcealedState();
}

class _ConcealedState extends State<Concealed> {
  _LockGateState? _gate;

  @override
  void initState() {
    super.initState();
    _gate = context.findAncestorStateOfType<_LockGateState>()?.._conceal(1);
  }

  @override
  void dispose() {
    _gate?._conceal(-1);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}

/// Whether the app lock stands between the person and the app: before it
/// is first passed, and from when it locks until it is passed again. A
/// screen holding what was read drops it meanwhile.
class LockShut extends InheritedWidget {
  const LockShut({super.key, required this.shut, required super.child});

  final bool shut;

  /// False under no lock.
  static bool of(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<LockShut>()?.shut ?? false;

  @override
  bool updateShouldNotify(LockShut old) => shut != old.shut;
}

/// Shows [child] only once the app lock is passed: as the app opens, and
/// when it was away for a minute. Where the lock is on, the app is
/// covered as soon as it stops being the one in use, so the system's list
/// of apps pictures the cover. A phone whose screen lock was taken
/// away shows nothing until it has one again, lock on or off.
class LockGate extends StatefulWidget {
  const LockGate({
    super.key,
    required this.lock,
    required this.now,
    required this.child,
  });

  final LockPort lock;
  final DateTime Function() now;
  final Widget child;

  static const away = Duration(minutes: 1);

  @override
  State<LockGate> createState() => _LockGateState();
}

class _LockGateState extends State<LockGate> {
  late final AppLifecycleListener _lifecycle;
  var _gate = _Gate.checking;
  var _shut = true;
  var _prompting = false;
  DateTime? _leftAt;
  var _covered = false;

  /// Taken as on until the phone has told.
  var _lockOn = true;

  /// The [Concealed] screens that are up.
  var _concealed = 0;

  void _conceal(int by) {
    final was = _concealed > 0;
    _concealed += by;
    if (was != _concealed > 0) unawaited(widget.lock.conceal(!was));
  }

  @override
  void initState() {
    super.initState();
    _lifecycle = AppLifecycleListener(
      onInactive: () => setState(() => _covered = _lockOn || _concealed > 0),
      onResume: () => setState(() => _covered = false),
      onHide: _left,
      onShow: _returned,
    );
    widget.lock.addListener(_changed);
    WidgetsBinding.instance.addPostFrameCallback((_) => _check(ask: true));
  }

  @override
  void dispose() {
    widget.lock.removeListener(_changed);
    _lifecycle.dispose();
    super.dispose();
  }

  void _to(_Gate gate) => setState(() {
    _gate = gate;
    // Looking again changes nothing until it has answered.
    if (gate != _Gate.checking) _shut = gate != _Gate.open;
  });

  Future<void> _changed() async => _lockOn = await widget.lock.isOn();

  /// The phone's own prompt may hide the app, which is not leaving it.
  void _left() {
    if (!_prompting) _leftAt ??= widget.now();
  }

  void _returned() {
    if (_prompting) return;
    final left = _leftAt;
    _leftAt = null;
    final gone = left == null ? Duration.zero : widget.now().difference(left);
    // A clock set back hides how long it was, so that counts as long.
    final long = gone >= LockGate.away || gone.isNegative;
    // Hidden before the first frame after a long absence.
    if (long) setState(() => _gate = _Gate.checking);
    _check(ask: long || _gate == _Gate.noScreenLock);
  }

  /// Reads what the phone says. [ask] locks where the lock is on;
  /// otherwise only a screen lock gone since is acted on.
  Future<void> _check({required bool ask}) async {
    var gate = _Gate.locked;
    try {
      if (!await widget.lock.hasScreenLock()) {
        gate = _Gate.noScreenLock;
      } else if (!ask) {
        return;
      } else {
        _lockOn = await widget.lock.isOn();
        if (!_lockOn) gate = _Gate.open;
      }
    } catch (error, stack) {
      // What cannot be read stays locked.
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
    }
    if (!mounted) return;
    _to(gate);
    if (gate == _Gate.locked) await _unlock();
  }

  Future<void> _unlock() async {
    if (_prompting || !mounted) return;
    _prompting = true;
    try {
      if (await widget.lock.unlock(Words.of(context).unlockReason)) {
        if (mounted) _to(_Gate.open);
      }
    } finally {
      _prompting = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final open = _gate == _Gate.open;
    return Stack(
      fit: StackFit.expand,
      children: [
        // Kept, so the person returns to where they were.
        Offstage(
          offstage: !open,
          child: ExcludeFocus(
            excluding: !open,
            child: LockShut(shut: _shut, child: widget.child),
          ),
        ),
        switch (_gate) {
          _Gate.open => const SizedBox.shrink(),
          _Gate.checking => ColoredBox(color: paletteOf(context).background),
          _Gate.locked => _Closed(
            title: 'garam',
            body: words.locked,
            action: words.unlock,
            onPressed: _unlock,
          ),
          _Gate.noScreenLock => _Closed(
            title: words.needScreenLock,
            body: words.needScreenLockHow,
          ),
        },
        if (open && _covered) ColoredBox(color: paletteOf(context).background),
      ],
    );
  }
}

class _Closed extends StatelessWidget {
  const _Closed({
    required this.title,
    required this.body,
    this.action,
    this.onPressed,
  });

  final String title;
  final String body;
  final String? action;
  final Future<void> Function()? onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Material(
      color: palette.background,
      child: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(
            LockMeasures.side,
            0,
            LockMeasures.side,
            LockMeasures.bottom,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(
                child: Center(
                  child: SingleChildScrollView(
                    child: Column(
                      children: [
                        Container(
                          width: LockMeasures.tile,
                          height: LockMeasures.tile,
                          alignment: Alignment.center,
                          decoration: BoxDecoration(
                            color: palette.muted,
                            borderRadius: BorderRadius.circular(
                              LockMeasures.tileRadius,
                            ),
                          ),
                          child: Line(
                            LineIcon.lock,
                            size: LockMeasures.icon,
                            color: palette.foreground,
                          ),
                        ),
                        const SizedBox(height: LockMeasures.titleTop),
                        Semantics(
                          header: true,
                          child: Text(
                            title,
                            textAlign: TextAlign.center,
                            style: LockMeasures.title.style(palette.foreground),
                          ),
                        ),
                        const SizedBox(height: LockMeasures.bodyTop),
                        Text(
                          body,
                          textAlign: TextAlign.center,
                          style: LockMeasures.body.style(
                            palette.mutedForeground,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
              if (action case final action?)
                ChoiceButtons(tall: true, [
                  (label: action, primary: true, onPressed: onPressed),
                ]),
            ],
          ),
        ),
      ),
    );
  }
}
