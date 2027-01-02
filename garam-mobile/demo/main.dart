// The app on a made-up PC: `flutter run -t demo/main.dart`. With
// GARAM_LINK it is a phone that no PC has approved.
import 'package:flutter/widgets.dart';
import 'package:garam_mobile/cowork/draft_store.dart';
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
import 'fake_shelf.dart';
import 'fake_tasks.dart';

const _tab = String.fromEnvironment('GARAM_TAB', defaultValue: 'chat');
const _link = bool.fromEnvironment('GARAM_LINK');

void main() => runApp(
  GaramApp(
    cowork: FakeCowork(),
    drafts: DraftStore(MemoryShelf()),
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
