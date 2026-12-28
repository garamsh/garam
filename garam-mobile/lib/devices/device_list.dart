import 'dart:async';

import 'package:flutter/material.dart';

import '../chat/chat_row.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/mix.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'add_confirm_screen.dart';
import 'add_done_screen.dart';
import 'add_kind_sheet.dart';
import 'add_late_screen.dart';
import 'add_show_screen.dart';
import 'device_icon.dart';
import 'devices_port.dart';
import 'pc_words.dart';
import 'remove_sheet.dart';
import 'scan_screen.dart';

/// The devices of the account, each but this one with the way to take it
/// away, and the way to allow a new one.
class DeviceList extends StatefulWidget {
  const DeviceList({super.key, required this.port, required this.now});

  final DevicesPort port;
  final DateTime Function() now;

  @override
  State<DeviceList> createState() => _DeviceListState();
}

enum _Failed { add, ended, remove }

class _DeviceListState extends State<DeviceList> {
  late final Stream<Devices> _devices = widget.port.watch();
  var _adding = false;
  _Failed? _failed;

  /// A change whose outcome is not read yet, and the PC it allows where it
  /// allows one.
  ({ResultUnknown result, _Failed what, AddAsk? added})? _unknown;

  /// The kind that was being added where adding failed.
  var _kind = DeviceKind.computer;

  void _report(Object error, StackTrace stack, _Failed what) {
    FlutterError.reportError(
      FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
    );
    if (mounted) setState(() => _failed = what);
  }

  void _clear() => setState(() {
    _failed = null;
    _unknown = null;
  });

  Future<void> _done(AddAsk added) => Navigator.of(context).push(
    MaterialPageRoute<void>(
      builder: (_) => AddDoneScreen(kind: added.kind, name: added.name),
    ),
  );

  Future<void> _checkAgain() async {
    final unknown = _unknown;
    if (unknown == null) return;
    try {
      final there = await unknown.result.check();
      if (!mounted || _unknown != unknown) return;
      _clear();
      if (!there) {
        setState(() => _failed = unknown.what);
      } else if (unknown.added case final added?) {
        await _done(added);
      }
    } on ResultUnknown {
      // It stays as it is said.
    } on Exception catch (error, stack) {
      _report(error, stack, unknown.what);
    }
  }

  Future<void> _add() async {
    if (_adding) return;
    _adding = true;
    _clear();
    try {
      final kind = await askKind(context);
      if (kind == null || !mounted) return;
      _kind = kind;
      // Begun again for as long as the person starts over.
      while (await _addOnce(kind)) {}
    } finally {
      _adding = false;
    }
  }

  /// One approval of a device of [kind]. It answers true where the time was
  /// over and the person starts again.
  Future<bool> _addOnce(DeviceKind kind) async {
    final navigator = Navigator.of(context);
    AddStart? begun;
    Object? allowed;
    try {
      final start = begun = await widget.port.add(kind);
      if (!mounted) return false;
      final AddAsk ask;
      switch (start) {
        case AddShow():
          final answer = await navigator.push<Object>(
            MaterialPageRoute(builder: (_) => AddShowScreen(show: start)),
          );
          if (answer == null || !mounted) return false;
          if (answer is Exception) throw answer;
          ask = answer as AddAsk;
        case AddScan():
          final code = await navigator.push<String>(
            MaterialPageRoute(
              builder: (context) => ScanScreen(
                scanner: start.scanner,
                aim: kind == DeviceKind.browser
                    ? Words.of(context).addAimBrowser
                    : Words.of(context).addAim,
              ),
            ),
          );
          if (code == null || !mounted) return false;
          ask = await start.read(code);
      }
      if (!mounted) return false;
      allowed = await navigator.push<Object>(
        MaterialPageRoute(builder: (_) => AddConfirmScreen(ask: ask)),
      );
      if (!mounted) return false;
      switch (allowed) {
        // Thrown to be told as one that ended on the way here.
        case final Exception over when over is! ResultUnknown:
          throw over;
        case true:
          await _done(ask);
        case false:
          setState(() => _failed = _Failed.add);
        case final ResultUnknown result:
          setState(
            () => _unknown = (result: result, what: _Failed.add, added: ask),
          );
      }
    } on AddTimedOut catch (error, stack) {
      if (!mounted) return false;
      // Only a shown code is started again from a screen of its own.
      if (kind != DeviceKind.phone) {
        _report(error, stack, _Failed.add);
        return false;
      }
      return await navigator.push<bool>(
            MaterialPageRoute(builder: (_) => const AddLateScreen()),
          ) ??
          false;
    } on AddEnded {
      if (mounted) setState(() => _failed = _Failed.ended);
    } on Exception catch (error, stack) {
      _report(error, stack, _Failed.add);
    } finally {
      // The new device may still be reading what was allowed.
      if (allowed != true && allowed is! ResultUnknown) {
        unawaited(begun?.cancel());
      }
    }
    return false;
  }

  Future<void> _remove(Device device) async {
    _clear();
    if (!await askRemove(context, device)) return;
    try {
      await widget.port.remove(device.id);
    } on ResultUnknown catch (result) {
      if (!mounted) return;
      setState(
        () => _unknown = (result: result, what: _Failed.remove, added: null),
      );
    } on Exception catch (error, stack) {
      _report(error, stack, _Failed.remove);
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    Widget note(String text, Color color) => Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: SettingsMeasures.side,
        vertical: SettingsMeasures.rowPad,
      ),
      child: Semantics(
        liveRegion: true,
        child: Text(text, style: SettingsMeasures.note.style(color)),
      ),
    );
    return StreamBuilder<Devices>(
      stream: _devices,
      builder: (context, snapshot) => Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(
              SettingsMeasures.side,
              SettingsMeasures.sectionTop,
              SettingsMeasures.side,
              SettingsMeasures.sectionBottom,
            ),
            child: Semantics(
              header: true,
              child: Text(
                words.devices,
                style: SettingsMeasures.section.style(palette.mutedForeground),
              ),
            ),
          ),
          if (snapshot.data?.state == ListState.behind)
            note(words.listBehind, palette.mutedForeground),
          if (snapshot.data?.state == ListState.forked)
            note(words.listForked, palette.danger),
          for (final device in snapshot.data?.devices ?? const <Device>[])
            _DeviceRow(
              device,
              now: widget.now,
              onRemove: snapshot.data?.state == ListState.forked
                  ? null
                  : () => _remove(device),
            ),
          if (_failed case final failed?)
            note(switch (failed) {
              _Failed.remove => words.removeFailed,
              _Failed.ended => words.addEnded,
              _Failed.add when _kind == DeviceKind.browser =>
                words.addFailedBrowser,
              _Failed.add when _kind == DeviceKind.phone =>
                words.addFailedPhone,
              _Failed.add => words.addFailed,
            }, palette.danger),
          if (_unknown != null) ...[
            note(words.resultUnknown, palette.danger),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton(
                onPressed: _checkAgain,
                child: Text(
                  words.checkAgain,
                  style: SettingsMeasures.note.style(palette.foreground),
                ),
              ),
            ),
          ],
          if (snapshot.data?.state != ListState.forked)
            Semantics(
              container: true,
              button: true,
              child: InkWell(
                onTap: _add,
                child: Container(
                  constraints: const BoxConstraints(
                    minHeight: DeviceMeasures.addRow,
                  ),
                  padding: const EdgeInsets.symmetric(
                    horizontal: SettingsMeasures.side,
                    vertical: SettingsMeasures.rowPad,
                  ),
                  child: Row(
                    spacing: SettingsMeasures.gap,
                    children: [
                      Line(
                        LineIcon.plus,
                        size: DeviceMeasures.icon,
                        color: palette.mutedForeground,
                      ),
                      Expanded(
                        child: Text(
                          words.addDevice,
                          style: SettingsMeasures.name.style(
                            palette.foreground,
                          ),
                        ),
                      ),
                      Line(
                        LineIcon.chevronForward,
                        size: DeviceMeasures.chevron,
                        color: palette.mutedForeground,
                      ),
                    ],
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _DeviceRow extends StatelessWidget {
  const _DeviceRow(this.device, {required this.now, required this.onRemove});

  final Device device;
  final DateTime Function() now;

  /// Null where nothing is taken away.
  final VoidCallback? onRemove;

  String _says(Words words) {
    if (device.awaiting.isNotEmpty) return words.removed;
    if (device.isThis) return words.thisPhone;
    if (device.hostsBots) {
      return device.connected ? words.botPcConnected : words.botPc;
    }
    if (device.linkedAt case final at?) {
      return words.linkedWhen(chatTime(at, now(), words));
    }
    return '';
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final awaiting = device.awaiting;
    final says = _says(words);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Container(
          constraints: const BoxConstraints(minHeight: SettingsMeasures.rowMin),
          padding: const EdgeInsets.symmetric(
            horizontal: SettingsMeasures.side,
            vertical: SettingsMeasures.rowPad,
          ),
          child: Row(
            spacing: SettingsMeasures.gap,
            children: [
              Line(
                deviceIcon(device.kind),
                size: DeviceMeasures.icon,
                color: muted,
              ),
              Expanded(
                child: MergeSemantics(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        device.name,
                        style: SettingsMeasures.name.style(
                          awaiting.isEmpty ? palette.foreground : muted,
                        ),
                      ),
                      if (says.isNotEmpty)
                        Text(says, style: SettingsMeasures.note.style(muted)),
                    ],
                  ),
                ),
              ),
              if (onRemove case final remove?
                  when !device.isThis && awaiting.isEmpty)
                _RemoveButton(name: device.name, onPressed: remove),
            ],
          ),
        ),
        if (awaiting.isNotEmpty)
          Container(
            margin: const EdgeInsets.fromLTRB(
              DeviceMeasures.warningStart,
              0,
              SettingsMeasures.side,
              DeviceMeasures.warningBottom,
            ),
            padding: const EdgeInsets.symmetric(
              horizontal: DeviceMeasures.warningSide,
              vertical: DeviceMeasures.warningTop,
            ),
            decoration: BoxDecoration(
              color: mixOklab(
                palette.warn,
                palette.background,
                DeviceMeasures.warningTint,
              ),
              borderRadius: BorderRadius.circular(DeviceMeasures.warningRadius),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  awaiting.length == 1
                      ? words.unconfirmed(
                          awaiting.first,
                          subjectParticle(awaiting.first),
                        )
                      : words.unconfirmedMany(awaiting.length),
                  style: DeviceMeasures.warningTitle.style(palette.foreground),
                ),
                const SizedBox(height: DeviceMeasures.warningGap),
                Text(
                  awaiting.length == 1
                      ? words.unconfirmedThen(awaiting.first)
                      : words.unconfirmedThenMany,
                  style: DeviceMeasures.warningText.style(palette.foreground),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

class _RemoveButton extends StatelessWidget {
  const _RemoveButton({required this.name, required this.onPressed});

  final String name;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final radius = BorderRadius.circular(DeviceMeasures.buttonRadius);
    // Which device, for a screen reader that reads the button alone.
    return Semantics(
      container: true,
      button: true,
      label: words.removeNamed(name),
      excludeSemantics: true,
      onTap: onPressed,
      child: InkWell(
        onTap: onPressed,
        borderRadius: radius,
        child: Container(
          constraints: const BoxConstraints(
            minWidth: DeviceMeasures.buttonWidth,
            minHeight: DeviceMeasures.buttonHeight,
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: DeviceMeasures.buttonSide,
          ),
          decoration: BoxDecoration(
            borderRadius: radius,
            border: Border.all(
              color: palette.foreground.withValues(alpha: ButtonMeasures.edge),
            ),
          ),
          child: Center(
            widthFactor: 1,
            heightFactor: 1,
            child: Text(
              words.removeDevice,
              style: DeviceMeasures.button.style(palette.foreground),
            ),
          ),
        ),
      ),
    );
  }
}
