import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../auth/lock_gate.dart';
import '../cards/cards_port.dart';
import '../comments/comments_port.dart';
import '../cowork/cowork_port.dart';
import '../auth/lock_port.dart';
import '../auth/session_gate.dart';
import '../design/theme.dart';
import '../devices/devices_port.dart';
import '../devices/link_port.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import '../messages/messages_port.dart';
import '../notices/notices_port.dart';
import '../inbox/inbox_port.dart';
import '../seats/seats_port.dart';
import '../tasks/tasks_port.dart';
import 'tab_shell.dart';
import '../sign_ins/ways_port.dart';

class GaramApp extends StatelessWidget {
  const GaramApp({
    super.key,
    required this.host,
    required this.lock,
    required this.session,
    this.link,
    this.devices,
    this.notices,
    this.tasks,
    this.inbox,
    this.seats,
    this.comments,
    this.cards,
    this.messages,
    this.startTab = AppTab.home,
    required this.cowork,
    this.now = DateTime.now,
    this.locale,
    this.themeMode = ThemeMode.system,
  });

  final HostPort host;
  final LockPort lock;
  final WaysPort session;

  /// Null where this build cannot link a phone to a PC, which is every
  /// release until linking is released.
  final LinkPort? link;

  /// Null where this build cannot list the account's devices, which is
  /// every release until remote use ships.
  final DevicesPort? devices;

  /// Null where this build sends no notifications.
  final NoticesPort? notices;

  /// Null where this build has no tasks.
  final TasksPort? tasks;

  /// Null where this build has no Inbox.
  final InboxPort? inbox;
  final SeatsPort? seats;
  final CommentsPort? comments;
  final CardsPort? cards;

  /// Null where this build has no messages.
  final MessagesPort? messages;
  final AppTab startTab;

  /// Where Cowork is read from.
  final CoworkPort cowork;
  final DateTime Function() now;

  /// Null follows the phone.
  final Locale? locale;
  final ThemeMode themeMode;

  @override
  Widget build(BuildContext context) => MaterialApp(
    title: 'garam',
    debugShowCheckedModeBanner: false,
    theme: garamTheme(Brightness.light),
    darkTheme: garamTheme(Brightness.dark),
    themeMode: themeMode,
    locale: locale,
    localizationsDelegates: Words.localizationsDelegates,
    supportedLocales: Words.supportedLocales,
    // Over the navigator, so no screen is shown past the lock.
    builder: (context, navigator) => _StatusBar(
      child: LockGate(lock: lock, now: now, child: navigator!),
    ),
    home: SessionGate(
      session: session,
      now: now,
      child: TabShell(
        host: host,
        lock: lock,
        session: session,
        link: link,
        devices: devices,
        notices: notices,
        tasks: tasks,
        inbox: inbox,
        seats: seats,
        comments: comments,
        cards: cards,
        messages: messages,
        startTab: startTab,
        cowork: cowork,
        now: now,
      ),
    ),
  );
}

/// Status bar marks that show on the theme's ground, for a screen that
/// says nothing of its own. Without it the light marks the camera asks
/// for stay over the screen that follows.
class _StatusBar extends StatelessWidget {
  const _StatusBar({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    final ground = Theme.of(context).brightness;
    return AnnotatedRegion<SystemUiOverlayStyle>(
      // The status bar alone: a whole style would also paint Android's
      // navigation bar.
      value: SystemUiOverlayStyle(
        statusBarBrightness: ground,
        statusBarIconBrightness: ground == Brightness.light
            ? Brightness.dark
            : Brightness.light,
      ),
      child: child,
    );
  }
}
