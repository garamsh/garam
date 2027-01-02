// The app on a made-up PC: `flutter run -t demo/main.dart`. With
// GARAM_LINK it is a phone that no PC has approved, and a garam-scene
// file in the app's temporary folder names a screen of scenes.dart to
// open. iOS gives Dart no environment to name it in.
import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/host/unlinked_host.dart';

import 'fake_cards.dart';
import 'fake_comments.dart';
import 'fake_cowork.dart';
import 'fake_host.dart';
import 'fake_inbox.dart';
import 'fake_seats.dart';
import 'fake_link.dart';
import 'fake_lock.dart';
import 'fake_messages.dart';
import 'fake_session.dart';
import 'fake_tasks.dart';
import 'scenes.dart';

const _tab = String.fromEnvironment('GARAM_TAB', defaultValue: 'chat');
const _link = bool.fromEnvironment('GARAM_LINK');

void main() {
  final temp = Directory.systemTemp.path;
  final asked = File('$temp/garam-scene');
  final name = asked.existsSync() ? asked.readAsStringSync() : null;
  final scene = scenes()[name];
  if (scene != null) {
    final (:app, :steps) = scene();
    runApp(app);
    // Written only where the screen was reached, which the pictures
    // are checked by.
    _play(steps).then((reached) {
      if (reached) File('$temp/garam-scene-reached').writeAsStringSync(name!);
    });
    return;
  }
  runApp(
    GaramApp(
      cowork: FakeCowork(),
      host: _link ? const UnlinkedHost() : FakeHost(),
      lock: FakeLock(on: false),
      session: FakeSession(),
      link: _link ? FakeLink() : null,
      tasks: _link ? null : FakeTasks(),
      inbox: _link ? null : FakeInbox(),
      seats: _link ? null : FakeSeats(),
      comments: _link ? null : FakeComments(),
      cards: _link ? null : FakeCards(),
      messages: _link ? null : FakeMessages(),
      startTab: AppTab.values.byName(_tab),
      now: () => demoNow,
    ),
  );
}

/// Takes each step once the screen has what it needs, and answers
/// whether every one was taken.
Future<bool> _play(List<Step> steps) async {
  for (final step in steps) {
    var tries = 0;
    var taken = false;
    do {
      // The screen before it finishes arriving first.
      await Future<void>.delayed(const Duration(milliseconds: 600));
      taken = step();
    } while (!taken && ++tries < 20);
    if (!taken) return false;
  }
  return true;
}
