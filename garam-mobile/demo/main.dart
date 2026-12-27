// The app on a made-up PC: `flutter run -t demo/main.dart`.
import 'package:flutter/widgets.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';

import 'fake_host.dart';
import 'fake_lock.dart';
import 'fake_session.dart';

const _tab = String.fromEnvironment('GARAM_TAB', defaultValue: 'chat');

void main() => runApp(
  GaramApp(
    host: FakeHost(),
    lock: FakeLock(on: false),
    session: FakeSession(),
    startTab: AppTab.values.byName(_tab),
    now: () => demoNow,
  ),
);
