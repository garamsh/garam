import 'dart:async';

import '../cowork/sign_out_warning.dart';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:package_info_plus/package_info_plus.dart';

import '../auth/lock_port.dart';
import '../auth/session_port.dart';
import '../deletion/delete_login_screen.dart';
import '../deletion/deletion_port.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/small_button.dart';
import '../design/sub_header.dart';
import '../design/theme.dart';
import '../devices/device_list.dart';
import '../devices/devices_port.dart';
import '../l10n/app_localizations.dart';
import '../notices/notices_port.dart';
import '../sign_ins/method_words.dart';
import '../sign_ins/sessions_screen.dart';
import '../sign_ins/ways_port.dart';
import '../sign_ins/ways_screen.dart';
import 'licences_screen.dart';

/// What the person sets on this phone.
class SettingsScreen extends StatefulWidget {
  const SettingsScreen({
    super.key,
    required this.lock,
    required this.session,
    required this.now,
    this.onRelink,
    this.devices,
    this.notices,
  });

  final LockPort lock;

  /// Null where this build cannot link devices.
  final DevicesPort? devices;

  /// Null where this build sends no notifications.
  final NoticesPort? notices;
  final DateTime Function() now;

  /// Joins the account's list, where this phone is in another.
  final VoidCallback? onRelink;
  final WaysPort session;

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

  /// The installed app's, null until the phone has told.
  String? _version;

  /// The names of the account's ways, empty until read.
  var _methods = '';

  @override
  void initState() {
    super.initState();
    unawaited(_readDeletion());
    unawaited(_readVersion());
    unawaited(_readMethods());
    widget.lock.isOn().then((on) {
      if (mounted) setState(() => _on = on);
    });
  }

  Future<void> _readVersion() async {
    try {
      final info = await PackageInfo.fromPlatform();
      if (mounted) setState(() => _version = info.version);
    } on PlatformException catch (error) {
      debugPrint('version not told: ${error.code}');
    } on MissingPluginException {
      // The row is left out.
    }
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

  /// The page the sign-up screens open.
  void _read(LegalPage page) => unawaited(
    widget.session.read(
      page,
      korean: Localizations.localeOf(context).languageCode == 'ko',
    ),
  );

  Future<void> _readMethods() async {
    try {
      final read = await widget.session.signInMethods();
      if (!mounted) return;
      final words = Words.of(context);
      setState(
        () => _methods = [
          for (final way in read.ways) methodName(words, way.kind),
        ].join(', '),
      );
    } on MethodRefused {
      // The row's screen reads again.
    }
  }

  Future<void> _openMethods() async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(builder: (_) => WaysScreen(port: widget.session)),
    );
    if (mounted) await _readMethods();
  }

  /// Turning the lock either way asks for the person once.
  Future<void> _toggle(bool on) async {
    if (_busy) return;
    _busy = true;
    try {
      final words = Words.of(context);
      final reason = on ? words.turnOnReason : words.turnOffReason;
      if (!await widget.lock.unlock(reason)) return;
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
    return Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SubHeader(words.settings),
            Expanded(
              child: ListView(
                children: [
                  if (widget.devices case final devices?)
                    DeviceList(
                      port: devices,
                      now: widget.now,
                      onRelink: widget.onRelink,
                    ),
                  ListenableBuilder(
                    listenable: widget.notices ?? const _Still(),
                    builder: (context, _) {
                      final state = widget.notices?.state;
                      return Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          _Section(
                            state == null
                                ? words.security
                                : words.notificationsAndSecurity,
                          ),
                          if (widget.notices case final notices?
                              when state == Notices.blocked)
                            _Row(
                              name: words.notifications,
                              note: words.notificationsBlocked,
                              end: SmallButton(
                                label: words.openSettings,
                                onPressed: notices.openSettings,
                              ),
                            )
                          else if (widget.notices case final notices?
                              when state != null)
                            _SwitchRow(
                              name: words.notifications,
                              note: words.notificationsSays,
                              on: state == Notices.on,
                              onTap: () => notices.turn(state != Notices.on),
                            ),
                          if (_on case final on?)
                            _SwitchRow(
                              name: words.appLock,
                              note: words.appLockSays,
                              on: on,
                              onTap: () => _toggle(!on),
                            ),
                        ],
                      );
                    },
                  ),
                  _Section(words.account),
                  _MethodsRow(_methods, onTap: _openMethods),
                  _SessionsRow(
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => SessionsScreen(
                          port: widget.session,
                          now: widget.now,
                        ),
                      ),
                    ),
                  ),
                  _ActionRow(
                    words.signOut,
                    color: palette.foreground,
                    onTap: () => signOutWarned(context, widget.session.signOut),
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
                  _Section(words.about),
                  _ActionRow(
                    words.terms,
                    color: palette.foreground,
                    opens: true,
                    onTap: () => _read(LegalPage.terms),
                  ),
                  _ActionRow(
                    words.privacyPolicy,
                    color: palette.foreground,
                    opens: true,
                    onTap: () => _read(LegalPage.privacy),
                  ),
                  _ActionRow(
                    words.licences,
                    color: palette.foreground,
                    opens: true,
                    onTap: () => Navigator.of(context).push(
                      MaterialPageRoute<void>(
                        builder: (_) => const LicencesScreen(),
                      ),
                    ),
                  ),
                  if (_version case final version?)
                    _VersionRow(version: version),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Where no notifications are sent there is nothing to listen to.
class _Still implements Listenable {
  const _Still();

  @override
  void addListener(VoidCallback listener) {}

  @override
  void removeListener(VoidCallback listener) {}
}

class _Section extends StatelessWidget {
  const _Section(this.label);

  final String label;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(
      SettingsMeasures.side,
      SettingsMeasures.sectionTop,
      SettingsMeasures.side,
      SettingsMeasures.sectionBottom,
    ),
    child: Semantics(
      header: true,
      child: Text(
        label,
        style: SettingsMeasures.section.style(
          paletteOf(context).mutedForeground,
        ),
      ),
    ),
  );
}

/// A setting's name and what it does, with what changes it at the end.
class _Row extends StatelessWidget {
  const _Row({required this.name, required this.note, required this.end});

  final String name;
  final String note;
  final Widget end;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Container(
      constraints: const BoxConstraints(minHeight: SettingsMeasures.rowMin),
      padding: const EdgeInsets.symmetric(
        horizontal: SettingsMeasures.side,
        vertical: SettingsMeasures.rowPad,
      ),
      child: Row(
        spacing: SettingsMeasures.gap,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  name,
                  style: SettingsMeasures.name.style(palette.foreground),
                ),
                Text(
                  note,
                  style: SettingsMeasures.note.style(palette.mutedForeground),
                ),
              ],
            ),
          ),
          end,
        ],
      ),
    );
  }
}

/// A setting that the whole row turns.
class _SwitchRow extends StatelessWidget {
  const _SwitchRow({
    required this.name,
    required this.note,
    required this.on,
    required this.onTap,
  });

  final String name;
  final String note;
  final bool on;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => MergeSemantics(
    child: Semantics(
      toggled: on,
      child: InkWell(
        onTap: onTap,
        child: _Row(
          name: name,
          note: note,
          end: _Switch(on: on),
        ),
      ),
    ),
  );
}

/// A row that is pressed for what it names, with a mark at the end where
/// it opens a page.
class _ActionRow extends StatelessWidget {
  const _ActionRow(
    this.label, {
    required this.color,
    required this.onTap,
    this.opens = false,
  });

  final String label;
  final Color color;
  final VoidCallback onTap;
  final bool opens;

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
        child: Row(
          spacing: SettingsMeasures.gap,
          children: [
            Expanded(
              child: Text(label, style: SettingsMeasures.action.style(color)),
            ),
            if (opens)
              Line(
                LineIcon.chevronForward,
                size: SettingsMeasures.chevron,
                color: paletteOf(context).mutedForeground,
              ),
          ],
        ),
      ),
    ),
  );
}

/// The app's version, which nothing is pressed on.
class _VersionRow extends StatelessWidget {
  const _VersionRow({required this.version});

  final String version;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return MergeSemantics(
      child: Container(
        constraints: const BoxConstraints(
          minHeight: SettingsMeasures.actionRow,
        ),
        padding: const EdgeInsets.symmetric(
          horizontal: SettingsMeasures.side,
          vertical: SettingsMeasures.rowPad,
        ),
        child: Row(
          spacing: SettingsMeasures.gap,
          children: [
            Expanded(
              child: Text(
                Words.of(context).version,
                style: SettingsMeasures.action.style(palette.foreground),
              ),
            ),
            Text(
              version,
              style: SettingsMeasures.version.style(palette.mutedForeground),
            ),
          ],
        ),
      ),
    );
  }
}

/// The way to the sign-in methods, with the ones there are under it.
class _MethodsRow extends StatelessWidget {
  const _MethodsRow(this.methods, {required this.onTap});

  final String methods;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    return MergeSemantics(
      child: Semantics(
        button: true,
        child: InkWell(
          onTap: onTap,
          child: Container(
            constraints: const BoxConstraints(
              minHeight: SettingsMeasures.actionRow,
            ),
            padding: const EdgeInsets.symmetric(
              horizontal: SettingsMeasures.side,
              vertical: SettingsMeasures.rowPad,
            ),
            child: Row(
              spacing: SettingsMeasures.gap,
              children: [
                Line(LineIcon.key, size: DeviceMeasures.icon, color: muted),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        Words.of(context).signInMethods,
                        style: SettingsMeasures.name.style(palette.foreground),
                      ),
                      if (methods.isNotEmpty)
                        Text(
                          methods,
                          style: SettingsMeasures.note.style(muted),
                        ),
                    ],
                  ),
                ),
                Line(
                  LineIcon.chevronForward,
                  size: DeviceMeasures.chevron,
                  color: muted,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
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

class _SessionsRow extends StatelessWidget {
  const _SessionsRow({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    return MergeSemantics(
      child: Semantics(
        button: true,
        child: InkWell(
          onTap: onTap,
          child: Container(
            constraints: const BoxConstraints(
              minHeight: SettingsMeasures.actionRow,
            ),
            padding: const EdgeInsets.symmetric(
              horizontal: SettingsMeasures.side,
              vertical: SettingsMeasures.rowPad,
            ),
            child: Row(
              spacing: SettingsMeasures.gap,
              children: [
                Line(LineIcon.person, size: DeviceMeasures.icon, color: muted),
                Expanded(
                  child: Text(
                    Words.of(context).sessions,
                    style: SettingsMeasures.name.style(palette.foreground),
                  ),
                ),
                Line(
                  LineIcon.chevronForward,
                  size: DeviceMeasures.chevron,
                  color: muted,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
