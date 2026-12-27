// The app on a made-up PC: `flutter run -t demo/main.dart`.
import 'package:flutter/widgets.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';

import 'fake_host.dart';

const _tab = String.fromEnvironment('GARAM_TAB', defaultValue: 'chat');

void main() => runApp(
  GaramApp(
    host: const FakeHost(),
    startTab: AppTab.values.byName(_tab),
    now: () => demoNow,
  ),
);
