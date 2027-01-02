// The app on a made-up PC: `flutter run -t demo/main.dart`. With
// GARAM_LINK it is a phone that no PC has approved, and a GARAM_SCENE in
// the environment opens one of the screens of scenes.dart.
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
  final scene = scenes()[Platform.environment['GARAM_SCENE']];
  if (scene != null) {
    final (:app, :steps) = scene();
    runApp(app);
    _play(steps);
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

/// Takes each step once the screen has what it needs.
Future<void> _play(List<Step> steps) async {
  for (final step in steps) {
    var tries = 0;
    do {
      // The screen before it finishes arriving first.
      await Future<void>.delayed(const Duration(milliseconds: 600));
    } while (!step() && ++tries < 20);
  }
}
