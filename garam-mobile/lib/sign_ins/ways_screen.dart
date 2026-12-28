import 'dart:async';

import 'package:flutter/material.dart';

import '../auth/form_page.dart';
import '../auth/session_port.dart';
import '../design/back_arrow.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../devices/pc_words.dart';
import '../l10n/app_localizations.dart';
import 'again_screen.dart';
import 'ask_screen.dart';
import 'email_way_screen.dart';
import 'method_sheet.dart';
import 'method_words.dart';
import 'way_mark.dart';
import 'ways_port.dart';

/// The ways the account signs in, and taking one off.
class WaysScreen extends StatefulWidget {
  const WaysScreen({super.key, required this.port});

  final WaysPort port;

  @override
  State<WaysScreen> createState() => _WaysScreenState();
}

class _WaysScreenState extends State<WaysScreen> {
  SignInMethods? _read;
  var _unread = false;
  var _busy = false;
  MethodRefusal? _refused;

  /// The kinds this phone can add, as garam offers them.
  var _offered = const <String>[];

  /// What was connected last, said under the list.
  String? _added;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    if (_unread) setState(() => _unread = false);
    try {
      final read = await widget.port.signInMethods();
      if (mounted) setState(() => _read = read);
    } on MethodRefused {
      if (mounted) setState(() => _unread = true);
      return;
    }
    try {
      final offers = await widget.port.offers();
      if (!mounted) return;
      setState(
        () => _offered = [
          for (final way in SignInWith.values)
            if (offers.ways.contains(way)) way.name,
          if (offers.email) 'email',
        ],
      );
    } on SignInRefused {
      // What cannot be offered is left out: taking off still works.
    }
  }

  /// Runs [send], signing in again where garam asks for a newer sign-in.
  /// Throws [MethodRefused] for every other refusal.
  Future<bool> _fresh(Future<void> Function() send) async {
    try {
      await send();
      return true;
    } on MethodRefused catch (refusal) {
      if (refusal.why != MethodRefusal.signInAgain) rethrow;
    }
    if (!mounted || !await _again(without: null)) return false;
    await send();
    return true;
  }

  Future<void> _connect(String kind) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _refused = null;
      _added = null;
    });
    final words = Words.of(context);
    final name = methodName(words, kind);
    var added = false;
    try {
      if (kind == 'email') {
        added =
            await Navigator.of(context).push<bool>(
              MaterialPageRoute(
                builder: (_) => EmailWayScreen(
                  port: widget.port,
                  asksPassword:
                      !(_read?.ways.any((way) => way.kind == 'username') ??
                          false),
                  send: _fresh,
                ),
              ),
            ) ??
            false;
      } else {
        final proven = await widget.port.proveProvider(
          SignInWith.values.byName(kind),
        );
        if (proven != null && mounted && await _ask(proven)) {
          added = await _fresh(proven.add);
        }
      }
    } on MethodRefused catch (refusal) {
      if (!mounted) return;
      if (refusal.why == MethodRefusal.elsewhere) {
        await _elsewhere(name);
      } else if (refusal.why != MethodRefusal.exists) {
        setState(() => _refused = refusal.why);
      }
    }
    if (!mounted) return;
    await _load();
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (added) _added = name;
    });
  }

  Future<bool> _ask(ProvenWay proven) async {
    final asked = await Navigator.of(context).push<bool>(
      MaterialPageRoute(
        builder: (_) =>
            AskScreen(nickname: _read?.nickname ?? '', proven: proven),
      ),
    );
    return asked ?? false;
  }

  Future<void> _elsewhere(String name) => showMethodSheet(
    context,
    title: Words.of(context).connectNot,
    text: Words.of(context).connectElsewhere(name),
    action: Words.of(context).acknowledge,
    cancels: false,
  );

  Future<void> _remove(String kind) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _refused = null;
      _added = null;
    });
    final words = Words.of(context);
    final name = methodName(words, kind);
    if (await showMethodSheet(
      context,
      title: words.disconnectAsk(name),
      text: words.disconnectMeans(name, meansParticle(name)),
      action: words.disconnect,
      danger: true,
    )) {
      await _send(kind, mayAsk: true);
      if (mounted) await _load();
    }
    if (mounted) setState(() => _busy = false);
  }

  /// Takes [kind] off. With [mayAsk], a refusal that signing in again
  /// lifts leads there, and the way is then asked for once more.
  Future<void> _send(String kind, {required bool mayAsk}) async {
    try {
      await widget.port.removeSignInMethod(kind);
    } on MethodRefused catch (refusal) {
      if (!mounted) return;
      final words = Words.of(context);
      final name = methodName(words, kind);
      switch (refusal.why) {
        case MethodRefusal.signInAgain when mayAsk:
          if (await _again(without: null)) await _send(kind, mayAsk: false);
        case MethodRefusal.otherWay when mayAsk:
          final again = await showMethodSheet(
            context,
            title: words.disconnectNotNow,
            text: words.disconnectOtherWay(name, meansParticle(name)),
            action: words.signInAgainTitle,
          );
          if (again && mounted && await _again(without: kind)) {
            await _send(kind, mayAsk: false);
          }
        case MethodRefusal.addedRecently:
          await showMethodSheet(
            context,
            title: words.disconnectNotNow,
            text: words.disconnectAddedRecently,
            action: words.acknowledge,
            cancels: false,
          );
        // The list, read again, says it.
        case MethodRefusal.last:
          break;
        default:
          setState(() => _refused = refusal.why);
      }
    }
  }

  /// Whether the person signed in again by a way other than [without].
  Future<bool> _again({required String? without}) async {
    final Offers offers;
    try {
      offers = await widget.port.offers();
    } on SignInRefused {
      if (mounted) setState(() => _refused = MethodRefusal.unreachable);
      return false;
    }
    if (!mounted) return false;
    final kinds = {
      for (final way in _read?.ways ?? const <SignInMethod>[])
        if (way.kind != without) way.kind,
    };
    final signed = await Navigator.of(context).push(
      MaterialPageRoute<bool>(
        builder: (_) => AgainScreen(
          port: widget.port,
          ways: {
            for (final way in offers.ways)
              if (kinds.contains(way.name)) way,
          },
          password: kinds.contains('email') || kinds.contains('username'),
        ),
      ),
    );
    return signed ?? false;
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final read = _read;
    return Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              constraints: const BoxConstraints(
                minHeight: ChatHeaderMeasures.minHeight,
              ),
              padding: const EdgeInsets.only(left: ChatHeaderMeasures.start),
              child: Row(
                children: [
                  const BackArrow(),
                  Expanded(
                    child: Semantics(
                      header: true,
                      child: Text(
                        words.signInMethods,
                        style: SettingsMeasures.title.style(palette.foreground),
                      ),
                    ),
                  ),
                ],
              ),
            ),
            Expanded(
              child: ListView(
                children: [
                  if (_unread)
                    Padding(
                      padding: const EdgeInsets.all(SettingsMeasures.side),
                      child: Column(
                        children: [
                          FormRefusal(words.unreachable),
                          WideButton(label: words.retry, onPressed: _load),
                        ],
                      ),
                    ),
                  if (read != null) ...[
                    Padding(
                      padding: const EdgeInsets.fromLTRB(
                        SettingsMeasures.side,
                        WaysMeasures.accountTop,
                        SettingsMeasures.side,
                        WaysMeasures.accountBottom,
                      ),
                      child: Text(
                        words.methodsAccount(read.nickname),
                        style: WaysMeasures.account.style(muted),
                      ),
                    ),
                    for (final way in read.ways)
                      _MethodRow(
                        way.kind,
                        action: words.disconnect,
                        named: words.disconnectNamed,
                        onPressed: read.ways.length < 2
                            ? null
                            : () => _remove(way.kind),
                      ),
                    for (final kind in _offered)
                      if (read.ways.every((way) => way.kind != kind))
                        _MethodRow(
                          kind,
                          action: words.connect,
                          named: words.connectNamed,
                          onPressed: () => _connect(kind),
                        ),
                    if (read.ways.length < 2) _note(words.onlyMethod, muted),
                    if (_added case final name?)
                      _note(words.connected(name), palette.foreground),
                  ],
                  if (_refused case final why?)
                    _note(methodRefusalWords(words, why), palette.danger),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _note(String text, Color color) => Padding(
    padding: const EdgeInsets.symmetric(
      horizontal: SettingsMeasures.side,
      vertical: WaysMeasures.notePad,
    ),
    child: Semantics(
      liveRegion: true,
      child: Text(text, style: WaysMeasures.note.style(color)),
    ),
  );
}

class _MethodRow extends StatelessWidget {
  const _MethodRow(
    this.kind, {
    required this.action,
    required this.named,
    required this.onPressed,
  });

  final String kind;

  /// What the row's button says, and what it is called with the way.
  final String action;
  final String Function(String way) named;

  /// Null where there is nothing to do with the way.
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final name = methodName(words, kind);
    final radius = BorderRadius.circular(DeviceMeasures.buttonRadius);
    return Container(
      constraints: const BoxConstraints(minHeight: SettingsMeasures.rowMin),
      padding: const EdgeInsets.symmetric(
        horizontal: SettingsMeasures.side,
        vertical: SettingsMeasures.rowPad,
      ),
      child: Row(
        spacing: SettingsMeasures.gap,
        children: [
          WayMark(kind, color: palette.foreground),
          Expanded(
            child: Text(
              name,
              style: WaysMeasures.name.style(palette.foreground),
            ),
          ),
          if (onPressed != null)
            Semantics(
              container: true,
              button: true,
              label: named(name),
              excludeSemantics: true,
              onTap: onPressed,
              child: InkWell(
                onTap: onPressed,
                borderRadius: radius,
                child: Container(
                  constraints: const BoxConstraints(
                    minWidth: WaysMeasures.buttonWidth,
                    minHeight: DeviceMeasures.buttonHeight,
                  ),
                  padding: const EdgeInsets.symmetric(
                    horizontal: DeviceMeasures.buttonSide,
                  ),
                  decoration: BoxDecoration(
                    borderRadius: radius,
                    border: Border.all(
                      color: palette.foreground.withValues(
                        alpha: ButtonMeasures.edge,
                      ),
                    ),
                  ),
                  child: Center(
                    widthFactor: 1,
                    heightFactor: 1,
                    child: Text(
                      action,
                      style: DeviceMeasures.button.style(palette.foreground),
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}
