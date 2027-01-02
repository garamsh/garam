// The screens a first install is pictured on, each with made-up data.
// tool/simulator-shots.sh names one in the file demo/main.dart reads.
import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart' show Tooltip;
import 'package:flutter/widgets.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/cowork/cowork_port.dart';
import 'package:garam_mobile/host/unlinked_host.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/l10n/app_localizations.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import 'fake_cards.dart';
import 'fake_comments.dart';
import 'fake_cowork.dart';
import 'fake_devices.dart';
import 'fake_host.dart';
import 'fake_inbox.dart';
import 'fake_link.dart';
import 'fake_lock.dart';
import 'fake_messages.dart';
import 'fake_notices.dart';
import 'fake_seats.dart';
import 'fake_session.dart';
import 'fake_tasks.dart';

/// One thing done on the way to a scene: false while it cannot be done yet.
typedef Step = bool Function();

/// An app as it starts, and what a person does in it to reach the screen.
typedef Scene = ({Widget app, List<Step> steps});

/// The scenes in the order a new person meets them.
Map<String, Scene Function()> scenes() {
  final words = lookupWords(const Locale('ko'));
  Step tap(String label) =>
      () => tapOn(label);
  return {
    'signin': () => (app: _signedOut(), steps: const []),
    'password': () => (app: _signedOut(), steps: [tap(words.signInPassword)]),
    'signed-in': () => (app: _new(askNotices: true), steps: const []),
    'home-empty': () => (app: _new(), steps: const []),
    'chat-empty': () => (app: _new(tab: AppTab.chat), steps: const []),
    'cowork-empty': () => (app: _new(tab: AppTab.cowork), steps: const []),
    'home': () => (app: _linked(AppTab.home), steps: const []),
    'chats': () => (app: _linked(AppTab.chat), steps: const []),
    'chat': () =>
        (app: _linked(AppTab.chat), steps: [tap(demoChats.first.botName)]),
    'devices': () => (app: _linked(AppTab.home), steps: [tap(words.settings)]),
    'scan': () =>
        (app: _new(), steps: [tap(words.linkPc), tap(words.linkScan)]),
    'confirm': () {
      final link = FakeLink();
      return (
        app: _new(link: link),
        steps: [tap(words.linkPc), tap(words.linkScan), _read(link)],
      );
    },
    'linked': () {
      final link = FakeLink();
      return (
        app: _new(link: link),
        steps: [
          tap(words.linkPc),
          tap(words.linkScan),
          _read(link),
          tap(words.linkConnect),
        ],
      );
    },
  };
}

/// The camera, which a scene leaves empty, reads a code.
Step _read(FakeLink link) => () {
  final see = link.see;
  see?.call('code');
  return see != null;
};

GaramApp _signedOut() => GaramApp(
  cowork: FakeCowork(),
  host: const UnlinkedHost(),
  lock: FakeLock(on: false),
  session: FakeSession(
    signedIn: false,
    ways: const {SignInWith.apple, SignInWith.google},
    email: true,
  ),
  now: () => demoNow,
);

/// A person who just signed in: no bot, no task and no PC.
GaramApp _new({
  AppTab tab = AppTab.home,
  FakeLink? link,
  bool askNotices = false,
}) => GaramApp(
  cowork: _EmptyCowork(),
  host: const UnlinkedHost(),
  lock: FakeLock(on: false),
  session: FakeSession(),
  link: link ?? FakeLink(),
  notices: FakeNotices(due: askNotices),
  tasks: FakeTasks(
    const TaskList(open: [], done: [], openCount: 0, doneCount: 0),
  )..organizations = const [],
  inbox: FakeInbox(const InboxList(rows: [], yours: 0)),
  startTab: tab,
  now: () => demoNow,
);

GaramApp _linked(AppTab tab) => GaramApp(
  cowork: FakeCowork(),
  host: FakeHost(),
  lock: FakeLock(on: false),
  session: FakeSession(),
  devices: FakeDevices(now: demoNow),
  notices: FakeNotices(),
  tasks: FakeTasks(),
  inbox: FakeInbox(),
  seats: FakeSeats(),
  comments: FakeComments(),
  cards: FakeCards(),
  messages: FakeMessages(),
  startTab: tab,
  now: () => demoNow,
);

class _EmptyCowork extends FakeCowork {
  @override
  Future<CoworkRecent> recent(CoworkOrg org) async => const CoworkRecent([]);

  @override
  Future<CoworkShelf> shelf(CoworkOrg org) async =>
      const CoworkShelf(pinned: [], tree: []);

  @override
  Future<CoworkFiles> files(CoworkOrg org, {String? after}) async =>
      const CoworkFiles([]);
}

var _pointer = 0;

/// Presses what reads [label] where a finger would reach it; false where
/// nothing of that name is in reach.
bool tapOn(String label) {
  Offset? at;
  int? view;
  void visit(Element element) {
    if (at != null) return;
    final named = switch (element.widget) {
      Text(:final data) => data == label,
      Semantics(:final properties) => properties.label == label,
      Tooltip(:final message) => message == label,
      _ => false,
    };
    if (named) {
      final target = element.findRenderObject();
      if (target is RenderBox && target.attached && target.hasSize) {
        final centre = target.localToGlobal(target.size.center(Offset.zero));
        final id = View.of(element).viewId;
        final hit = HitTestResult();
        WidgetsBinding.instance.hitTestInView(hit, centre, id);
        // Not what another screen covers, or a hidden tab keeps.
        if (hit.path.any((entry) => entry.target == target)) {
          at = centre;
          view = id;
          return;
        }
      }
    }
    element.visitChildren(visit);
  }

  WidgetsBinding.instance.rootElement?.visitChildren(visit);
  if (at == null) return false;
  _pointer++;
  GestureBinding.instance
    ..handlePointerEvent(
      PointerDownEvent(pointer: _pointer, position: at!, viewId: view!),
    )
    ..handlePointerEvent(
      PointerUpEvent(pointer: _pointer, position: at!, viewId: view!),
    );
  return true;
}
