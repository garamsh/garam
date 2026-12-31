import 'dart:async';

import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/small_button.dart';
import '../design/sub_header.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'method_sheet.dart';
import 'sessions_port.dart';

/// Where the account is signed in, and signing another device out.
class SessionsScreen extends StatefulWidget {
  const SessionsScreen({super.key, required this.port, required this.now});

  final SessionsPort port;
  final DateTime Function() now;

  @override
  State<SessionsScreen> createState() => _SessionsScreenState();
}

class _SessionsScreenState extends State<SessionsScreen> {
  /// The other devices, null until read.
  List<SignedInDevice>? _others;
  var _unread = false;
  var _busy = false;

  /// What became of the last sign-out, said over the list.
  String? _done;
  var _failed = false;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    if (_unread) setState(() => _unread = false);
    try {
      final read = await widget.port.signedInDevices();
      if (!mounted) return;
      setState(
        () => _others = [
          for (final device in read)
            if (!device.current) device,
        ],
      );
    } on SessionsFailed {
      if (mounted) setState(() => _unread = true);
    }
  }

  /// Signs [devices] out, each whatever became of the one before, and
  /// takes off the list those that were.
  Future<void> _signOut(List<SignedInDevice> devices, {String? named}) async {
    var failed = false;
    for (final device in devices) {
      try {
        await widget.port.signOutDevice(device.id);
        if (!mounted) return;
        setState(
          () => _others = [
            for (final other in _others ?? const <SignedInDevice>[])
              if (other.id != device.id) other,
          ],
        );
      } on SessionsFailed {
        failed = true;
      }
    }
    if (!mounted) return;
    setState(() {
      _failed = failed;
      _done = failed || named == null
          ? null
          : Words.of(context).signedOutOf(named);
    });
  }

  /// Asks, and signs [devices] out where the person says so.
  Future<void> _ask(
    String title,
    String text,
    List<SignedInDevice> devices, {
    String? named,
  }) async {
    if (_busy) return;
    _busy = true;
    try {
      final yes = await showMethodSheet(
        context,
        title: title,
        text: text,
        action: Words.of(context).signOut,
      );
      if (!yes || !mounted) return;
      setState(() {
        _done = null;
        _failed = false;
      });
      await _signOut(devices, named: named);
    } finally {
      _busy = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SubHeader(words.sessions),
            Expanded(child: _unread ? _notRead(context) : _list(context)),
          ],
        ),
      ),
    );
  }

  Widget _notRead(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(
          SessionsMeasures.unreadSide,
          0,
          SessionsMeasures.unreadSide,
          SessionsMeasures.unreadBottom,
        ),
        child: Column(
          children: [
            Semantics(
              header: true,
              child: Text(
                words.sessionsUnread,
                textAlign: TextAlign.center,
                style: WaysMeasures.sheetTitle.style(palette.foreground),
              ),
            ),
            const SizedBox(height: WaysMeasures.textTop),
            Text(
              words.sessionsUnreadWhy,
              textAlign: TextAlign.center,
              style: WaysMeasures.sheetText.style(palette.mutedForeground),
            ),
            const SizedBox(height: SessionsMeasures.retryTop),
            IntrinsicWidth(
              child: WideButton(
                label: words.retry,
                onPressed: _load,
                height: SessionsMeasures.retryHeight,
                side: SessionsMeasures.retrySide,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _list(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final others = _others;
    if (others == null) return const SizedBox.shrink();
    final apple = Theme.of(context).platform == TargetPlatform.iOS;
    final said = _failed ? words.signOutDeviceFailed : _done;
    return ListView(
      children: [
        _SessionRow(
          icon: LineIcon.phone,
          name: words.thisPhone,
          detail: apple ? words.iphoneApp : words.androidApp,
        ),
        if (others.isNotEmpty || said != null)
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
                words.otherDevices,
                style: SettingsMeasures.section.style(palette.mutedForeground),
              ),
            ),
          ),
        if (said != null)
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: SettingsMeasures.side,
              vertical: WaysMeasures.notePad,
            ),
            child: Semantics(
              liveRegion: true,
              child: Text(
                said,
                style: WaysMeasures.note.style(
                  _failed ? palette.danger : palette.foreground,
                ),
              ),
            ),
          ),
        for (final device in others) _other(context, device),
        if (others.isNotEmpty)
          Semantics(
            container: true,
            button: true,
            child: InkWell(
              onTap: () => unawaited(
                _ask(words.signOutOthersAsk, words.signOutOthersMeans, others),
              ),
              child: Container(
                constraints: const BoxConstraints(
                  minHeight: SettingsMeasures.actionRow,
                ),
                alignment: Alignment.centerLeft,
                padding: const EdgeInsets.symmetric(
                  horizontal: SettingsMeasures.side,
                  vertical: SettingsMeasures.rowPad,
                ),
                child: Text(
                  words.signOutOthers,
                  style: SettingsMeasures.name.style(palette.foreground),
                ),
              ),
            ),
          ),
      ],
    );
  }

  Widget _other(BuildContext context, SignedInDevice device) {
    final words = Words.of(context);
    final name = device.browser
        ? words.browser
        : device.name.isEmpty
        ? words.anApp
        : device.name;
    return _SessionRow(
      key: ValueKey(device.id),
      icon: device.browser
          ? LineIcon.globe
          // What the phone app calls itself (lib/main.dart).
          : device.name == 'iPhone' || device.name == 'Android'
          ? LineIcon.phone
          : LineIcon.computer,
      name: name,
      detail: _when(context, device),
      end: SmallButton(
        label: words.signOut,
        semanticsLabel: words.signOutNamed(name),
        onPressed: () => unawaited(
          _ask(words.signOutDeviceAsk(name), words.signOutDeviceMeans, [
            device,
          ], named: name),
        ),
      ),
    );
  }

  String _when(BuildContext context, SignedInDevice device) {
    final words = Words.of(context);
    String day(DateTime at) =>
        DateFormat.MMMd(words.localeName).format(at.toLocal());
    final used = device.usedAt?.toLocal();
    if (used == null) return words.signedInOn(day(device.createdAt));
    final now = widget.now().toLocal();
    if (DateUtils.isSameDay(used, now)) return words.usedToday;
    final before = DateTime(now.year, now.month, now.day - 1);
    if (DateUtils.isSameDay(used, before)) return words.usedYesterday;
    return words.usedOn(day(used));
  }
}

class _SessionRow extends StatelessWidget {
  const _SessionRow({
    super.key,
    required this.icon,
    required this.name,
    required this.detail,
    this.end,
  });

  final LineIcon icon;
  final String name;
  final String detail;
  final Widget? end;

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
          ExcludeSemantics(
            child: Line(
              icon,
              size: DeviceMeasures.icon,
              color: palette.mutedForeground,
            ),
          ),
          Expanded(
            child: MergeSemantics(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    name,
                    style: SettingsMeasures.name.style(palette.foreground),
                  ),
                  Text(
                    detail,
                    style: SettingsMeasures.note.style(palette.mutedForeground),
                  ),
                ],
              ),
            ),
          ),
          ?end,
        ],
      ),
    );
  }
}
