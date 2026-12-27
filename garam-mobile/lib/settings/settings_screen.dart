import 'dart:async';

import 'package:flutter/material.dart';

import '../auth/lock_port.dart';
import '../deletion/delete_login_screen.dart';
import '../deletion/deletion_port.dart';
import '../design/back_arrow.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../devices/device_list.dart';
import '../devices/devices_port.dart';
import '../l10n/app_localizations.dart';

/// What the person sets on this phone.
class SettingsScreen extends StatefulWidget {
  const SettingsScreen({
    super.key,
    required this.lock,
    required this.session,
    required this.now,
    this.devices,
  });

  final LockPort lock;

  /// Null where this build cannot link devices.
  final DevicesPort? devices;
  final DateTime Function() now;
  final DeletionPort session;

  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends State<SettingsScreen> {
  /// Null until the phone has told.
  bool? _on;
  var _busy = false;

  /// Whether the account's deletion has a row: not until the deployment
  /// has said, and not where it takes none. A read that failed keeps it.
  var _deletable = false;

  @override
  void initState() {
    super.initState();
    unawaited(_readDeletion());
    widget.lock.isOn().then((on) {
      if (mounted) setState(() => _on = on);
    });
  }

  Future<void> _readDeletion() async {
    var deletable = true;
    try {
      deletable = (await widget.session.deletion()).offered;
    } on DeletionRefused {
      // Entering it reads again.
    }
    if (mounted) setState(() => _deletable = deletable);
  }

  /// Turning the lock off asks for the person once more.
  Future<void> _toggle(bool on) async {
    if (_busy) return;
    _busy = true;
    try {
      final words = Words.of(context);
      if (!on && !await widget.lock.unlock(words.turnOffReason)) return;
      await widget.lock.setOn(on);
      if (mounted) setState(() => _on = on);
    } finally {
      _busy = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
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
                        words.settings,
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
                  if (widget.devices case final devices?)
                    DeviceList(port: devices, now: widget.now),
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
                        words.security,
                        style: SettingsMeasures.section.style(muted),
                      ),
                    ),
                  ),
                  if (_on case final on?)
                    MergeSemantics(
                      child: Semantics(
                        toggled: on,
                        child: InkWell(
                          onTap: () => _toggle(!on),
                          child: Container(
                            constraints: const BoxConstraints(
                              minHeight: SettingsMeasures.rowMin,
                            ),
                            padding: const EdgeInsets.symmetric(
                              horizontal: SettingsMeasures.side,
                              vertical: SettingsMeasures.rowPad,
                            ),
                            child: Row(
                              spacing: SettingsMeasures.gap,
                              children: [
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Text(
                                        words.appLock,
                                        style: SettingsMeasures.name.style(
                                          palette.foreground,
                                        ),
                                      ),
                                      Text(
                                        words.appLockSays,
                                        style: SettingsMeasures.note.style(
                                          muted,
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                                _Switch(on: on),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ),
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
                        words.account,
                        style: SettingsMeasures.section.style(muted),
                      ),
                    ),
                  ),
                  _ActionRow(
                    words.signOut,
                    color: palette.foreground,
                    onTap: widget.session.signOut,
                  ),
                  if (_deletable)
                    _ActionRow(
                      words.deleteAccount,
                      color: palette.danger,
                      onTap: () => Navigator.of(context).push(
                        MaterialPageRoute<void>(
                          builder: (_) =>
                              DeleteLoginScreen(port: widget.session),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// A row that is pressed for what it names.
class _ActionRow extends StatelessWidget {
  const _ActionRow(this.label, {required this.color, required this.onTap});

  final String label;
  final Color color;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    container: true,
    button: true,
    child: InkWell(
      onTap: onTap,
      child: Container(
        constraints: const BoxConstraints(
          minHeight: SettingsMeasures.actionRow,
        ),
        alignment: Alignment.centerLeft,
        padding: const EdgeInsets.symmetric(
          horizontal: SettingsMeasures.side,
          vertical: SettingsMeasures.rowPad,
        ),
        child: Text(label, style: SettingsMeasures.action.style(color)),
      ),
    ),
  );
}

/// The drawing's switch; the row around it takes the press.
class _Switch extends StatelessWidget {
  const _Switch({required this.on});

  final bool on;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return AnimatedContainer(
      duration: const Duration(milliseconds: 150),
      width: SettingsMeasures.switchWidth,
      height: SettingsMeasures.switchHeight,
      padding: const EdgeInsets.all(SettingsMeasures.switchInset),
      alignment: on ? Alignment.centerRight : Alignment.centerLeft,
      decoration: ShapeDecoration(
        color: on ? palette.primary : palette.input,
        shape: const StadiumBorder(),
      ),
      child: Container(
        width: SettingsMeasures.knob,
        height: SettingsMeasures.knob,
        decoration: BoxDecoration(
          color: on ? palette.primaryForeground : palette.background,
          shape: BoxShape.circle,
        ),
      ),
    );
  }
}
