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
import 'devices_port.dart';
import 'pc_words.dart';
import 'remove_sheet.dart';
import 'scan_screen.dart';

/// The devices of the account, each but this one with the way to take it
/// away, and the way to allow a new PC.
class DeviceList extends StatefulWidget {
  const DeviceList({super.key, required this.port, required this.now});

  final DevicesPort port;
  final DateTime Function() now;

  @override
  State<DeviceList> createState() => _DeviceListState();
}

enum _Failed { add, remove }

class _DeviceListState extends State<DeviceList> {
  late final Stream<List<Device>> _devices = widget.port.watch();
  var _adding = false;
  _Failed? _failed;

  void _report(Object error, StackTrace stack, _Failed what) {
    FlutterError.reportError(
      FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
    );
    if (mounted) setState(() => _failed = what);
  }

  Future<void> _add() async {
    if (_adding) return;
    _adding = true;
    setState(() => _failed = null);
    final navigator = Navigator.of(context);
    AddScan? scan;
    bool? allowed;
    try {
      final begun = scan = await widget.port.add();
      if (!mounted) return;
      final code = await navigator.push<String>(
        MaterialPageRoute(
          builder: (context) =>
              ScanScreen(scanner: begun.scanner, aim: Words.of(context).addAim),
        ),
      );
      if (code == null || !mounted) return;
      final ask = await begun.read(code);
      if (!mounted) return;
      allowed = await navigator.push<bool>(
        MaterialPageRoute(builder: (_) => AddConfirmScreen(ask: ask)),
      );
      if (!mounted) return;
      if (allowed == true) {
        await navigator.push(
          MaterialPageRoute<void>(
            builder: (_) => AddDoneScreen(pcName: ask.pcName),
          ),
        );
      } else if (allowed == false) {
        setState(() => _failed = _Failed.add);
      }
    } on Exception catch (error, stack) {
      _report(error, stack, _Failed.add);
    } finally {
      // The new PC may still be reading what was allowed.
      if (allowed != true) unawaited(scan?.cancel());
      _adding = false;
    }
  }

  Future<void> _remove(Device device) async {
    setState(() => _failed = null);
    if (!await askRemove(context, device)) return;
    try {
      await widget.port.remove(device.id);
    } on Exception catch (error, stack) {
      _report(error, stack, _Failed.remove);
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return StreamBuilder<List<Device>>(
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
          for (final device in snapshot.data ?? const <Device>[])
            _DeviceRow(
              device,
              now: widget.now,
              onRemove: () => _remove(device),
            ),
          if (_failed case final failed?)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: SettingsMeasures.side,
                vertical: SettingsMeasures.rowPad,
              ),
              child: Semantics(
                liveRegion: true,
                child: Text(
                  failed == _Failed.add ? words.addFailed : words.removeFailed,
                  style: SettingsMeasures.note.style(palette.danger),
                ),
              ),
            ),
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
                        style: SettingsMeasures.name.style(palette.foreground),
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
  final VoidCallback onRemove;

  String _says(Words words) {
    if (device.unconfirmedBy != null) return words.removed;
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
    final unconfirmed = device.unconfirmedBy;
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
                device.kind == DeviceKind.phone
                    ? LineIcon.phone
                    : LineIcon.computer,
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
                          unconfirmed == null ? palette.foreground : muted,
                        ),
                      ),
                      if (says.isNotEmpty)
                        Text(says, style: SettingsMeasures.note.style(muted)),
                    ],
                  ),
                ),
              ),
              if (!device.isThis && unconfirmed == null)
                _RemoveButton(name: device.name, onPressed: onRemove),
            ],
          ),
        ),
        if (unconfirmed != null)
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
                  words.unconfirmed(unconfirmed, subjectParticle(unconfirmed)),
                  style: DeviceMeasures.warningTitle.style(palette.foreground),
                ),
                const SizedBox(height: DeviceMeasures.warningGap),
                Text(
                  words.unconfirmedThen(unconfirmed),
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
