import 'package:flutter/material.dart';

import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'tab_shell.dart';

class GaramApp extends StatelessWidget {
  const GaramApp({
    super.key,
    required this.host,
    this.startTab = AppTab.home,
    this.now = DateTime.now,
    this.locale,
    this.themeMode = ThemeMode.system,
  });

  final HostPort host;
  final AppTab startTab;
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
    home: TabShell(host: host, startTab: startTab, now: now),
  );
}
