// Draws the screens on a made-up PC into build/shots/ and measures the
// chat list against the approved drawing: `make shots`.
import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:package_info_plus/package_info_plus.dart';
import 'package:garam_mobile/seats/seats_port.dart';
import 'package:garam_mobile/cards/card_screen.dart';
import 'package:garam_mobile/cards/cards_port.dart';
import 'package:garam_mobile/host/bot_look.dart';
import 'package:garam_mobile/inbox/mail_screen.dart';
import 'package:garam_mobile/tasks/task_list_screen.dart';
import 'package:garam_mobile/tasks/task_sheets.dart';
import 'package:garam_mobile/design/stage_glyph.dart';
import 'package:garam_mobile/design/head_button.dart';
import 'package:garam_mobile/comments/reply.dart';
import 'package:garam_mobile/tasks/share_sheet.dart';
import 'package:garam_mobile/comments/comment_row.dart';
import 'package:garam_mobile/tasks/task_screen.dart';
import 'package:garam_mobile/comments/comments_port.dart';
import 'package:garam_mobile/comments/comment_screen.dart';
import 'package:garam_mobile/design/segments.dart';
import 'package:garam_mobile/cowork/page_body.dart';
import 'package:garam_mobile/cowork/page_blocks.dart';
import 'package:garam_mobile/cowork/cowork_rows.dart';
import 'package:garam_mobile/design/small_button.dart';
import 'package:garam_mobile/devices/page_tile.dart';
import 'package:garam_mobile/notices/notices_port.dart';
import 'package:garam_mobile/notices/notify_ask_screen.dart';
import 'package:garam_mobile/chat/conversation.dart';
import 'package:garam_mobile/app/garam_app.dart';
import 'package:garam_mobile/app/tab_shell.dart';
import 'package:garam_mobile/auth/lock_port.dart';
import 'package:garam_mobile/design/crew.dart';
import 'package:garam_mobile/devices/qr_card.dart';
import 'package:garam_mobile/devices/add_show_screen.dart';
import 'package:garam_mobile/devices/add_stop_screen.dart';
import 'package:garam_mobile/devices/number_entry_screen.dart';
import 'package:garam_mobile/devices/number_show_screen.dart';
import 'package:garam_mobile/devices/add_confirm_screen.dart';
import 'package:garam_mobile/devices/add_done_screen.dart';
import 'package:garam_mobile/devices/device_list.dart';
import 'package:garam_mobile/devices/devices_port.dart';
import 'package:garam_mobile/devices/link_confirm_screen.dart';
import 'package:garam_mobile/devices/link_port.dart';
import 'package:garam_mobile/devices/phone_keys.dart';
import 'package:garam_mobile/devices/link_page.dart';
import 'package:garam_mobile/devices/pc_drawing.dart';
import 'package:garam_mobile/auth/password_screen.dart';
import 'package:garam_mobile/auth/code_screen.dart';
import 'package:garam_mobile/auth/register_screen.dart';
import 'package:garam_mobile/auth/tick_row.dart';
import 'package:garam_mobile/auth/form_page.dart';
import 'package:garam_mobile/auth/wordmark.dart';
import 'package:garam_mobile/auth/age_screen.dart';
import 'package:garam_mobile/auth/apple_button.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/deletion/deletion_port.dart';
import 'package:garam_mobile/sign_ins/ways_port.dart';
import 'package:garam_mobile/design/wide_button.dart';
import 'package:garam_mobile/design/back_arrow.dart';
import 'package:garam_mobile/design/measures.dart';
import 'package:garam_mobile/settings/settings_screen.dart';
import 'package:garam_mobile/chat/chat_header.dart';
import 'package:garam_mobile/chat/composer.dart';
import 'package:garam_mobile/chat/reply.dart';
import 'package:garam_mobile/chat/chat_row.dart';
import 'package:garam_mobile/chat/space_mark.dart';
import 'package:garam_mobile/design/bot_avatar.dart';
import 'package:garam_mobile/design/icons.dart';
import 'package:garam_mobile/design/initial_avatar.dart';
import 'package:garam_mobile/home/entry_card.dart';
import 'package:garam_mobile/home/send_screen.dart';
import 'package:garam_mobile/home/entry_row.dart';
import 'package:garam_mobile/inbox/inbox_port.dart';
import 'package:garam_mobile/messages/messages_port.dart';
import 'package:garam_mobile/design/screen_header.dart';
import 'package:garam_mobile/design/type.dart';
import 'package:garam_mobile/host/host_port.dart';
import 'package:garam_mobile/host/unlinked_host.dart';
import 'package:garam_mobile/tasks/question_screen.dart';
import 'package:garam_mobile/tasks/tasks_port.dart';

import '../demo/fake_seats.dart';
import '../demo/fake_comments.dart';
import '../demo/fake_cowork.dart';
import '../demo/fake_cards.dart';
import '../demo/fake_host.dart';
import '../demo/fake_inbox.dart';
import '../demo/fake_devices.dart';
import '../demo/fake_link.dart';
import '../demo/fake_lock.dart';
import '../demo/fake_messages.dart';
import '../demo/fake_notices.dart';
import '../demo/fake_session.dart';
import '../demo/fake_tasks.dart';
import 'drawing.dart' as drawing;

const _screen = Key('screen');
final _out = Directory('build/shots');

/// A phone as the drawings frame it, in logical pixels.
typedef Phone = ({
  String name,
  TargetPlatform platform,
  Size size,
  double top,
  double bottom,
  double largest,
});

const Phone _iphone = (
  name: 'ios',
  platform: TargetPlatform.iOS,
  size: Size(390, 844),
  top: 47,
  bottom: 34,
  largest: 3.12,
);
const Phone _android = (
  name: 'android',
  platform: TargetPlatform.android,
  size: Size(412, 915),
  top: 40,
  bottom: 24,
  largest: 2,
);

Future<void> _show(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  AppTab tab = AppTab.chat,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  HostPort? host,
  LockPort? lock,
  WaysPort? session,
  LinkPort? link,
  DevicesPort? devices,
  NoticesPort? notices,
  TasksPort? tasks,
  InboxPort? inbox,
  CommentsPort? comments,
  SeatsPort? seats,
  MessagesPort? messages,
}) async {
  tester.view.devicePixelRatio = 2;
  tester.view.physicalSize = (size ?? phone.size) * 2;
  final padding = FakeViewPadding(top: phone.top * 2, bottom: phone.bottom * 2);
  tester.view.padding = padding;
  tester.view.viewPadding = padding;
  tester.platformDispatcher.textScaleFactorTestValue = textScale;
  await tester.pumpWidget(const SizedBox());
  await tester.pumpWidget(
    RepaintBoundary(
      key: _screen,
      child: GaramApp(
        cowork: FakeCowork(),
        host: host ?? FakeHost(),
        lock: lock ?? FakeLock(on: false),
        session: session ?? FakeSession(),
        link: link,
        devices: devices,
        notices: notices,
        tasks: tasks,
        inbox: inbox,
        comments: comments,
        seats: seats,
        messages: messages,
        startTab: tab,
        themeMode: theme,
        locale: const Locale('ko'),
        now: () => demoNow,
      ),
    ),
  );
  await tester.pump(const Duration(milliseconds: 300));
  await _loadImages(tester);
}

Future<void> _loadImages(WidgetTester tester) async {
  await tester.runAsync(() async {
    for (final element in find.byType(Image).evaluate().toList()) {
      await precacheImage((element.widget as Image).image, element);
    }
  });
  await tester.pump();
}

Future<void> _turned(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 500));
}

/// One side of Cowork, by the word on its segment.
Future<void> _showCowork(
  WidgetTester tester,
  Phone phone, {
  String? side,
  bool page = false,
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.cowork,
  );
  if (side != null) {
    await tester.tap(find.text(side).first);
    await _turned(tester);
  }
  // The drawing has the budget open in its place.
  if (side == '페이지' && textScale == 1) {
    await tester.tap(find.bySemanticsLabel('안의 페이지 보기').at(1));
    await _turned(tester);
  }
  if (page) {
    await tester.tap(find.text('신제품 출시'));
    await _turned(tester);
  }
}

Map<String, Finder> _coworkParts() {
  final row = find.byType(CoworkRow).first;
  // Title, time, what it is under, then who or how big.
  final words = find.descendant(of: row, matching: find.byType(Text));
  return {
    'title': find.text('Cowork').first,
    'segments': find
        .descendant(
          of: find.byType(Segments),
          matching: find.byType(DecoratedBox),
        )
        .first,
    'day head': find.byType(CoworkHead).first,
    'row': row,
    'row icon': find.descendant(of: row, matching: find.byType(Line)),
    'row title': words.at(0),
    'row time': words.at(1),
    'row under': words.at(2),
    'row size': words.at(3),
    'second head': find.byType(CoworkHead).at(1),
  };
}

Map<String, Finder> _treeParts() {
  final rows = find.byType(CoworkTreeRow);
  Finder of(int at, Finder what) =>
      find.descendant(of: rows.at(at), matching: what);
  return {
    'pinned head': find.byType(CoworkHead).first,
    'pinned row': rows.first,
    'page icon': of(0, find.byType(Line)).first,
    'page title': of(0, find.byType(Text)),
    'pages head': find.byType(CoworkHead).at(1),
    // The first page under the open budget: two pinned, three before it.
    'inner icon': of(5, find.byType(Line)).first,
    'chevron': of(1, find.byType(Line)).last,
  };
}

Map<String, Finder> _pageParts() {
  Finder within(Finder under, Finder what) =>
      find.descendant(of: under, matching: what).first;
  final card = find.byType(PageCard).first;
  return {
    'back': within(find.byType(BackArrow), find.byType(Line)),
    'title': find.text('신제품 출시').last,
    'byline': find
        .ancestor(of: find.byType(InitialAvatar), matching: find.byType(Row))
        .first,
    'face': find.byType(InitialAvatar),
    'note': within(
      find.byWidgetPredicate((w) => w is BlockView && w.block is Note),
      find.byType(Container),
    ),
    'heading': find.text('할 일', findRichText: true),
    'todo': find
        .byWidgetPredicate((w) => w is BlockView && w.block is TodoLine)
        .first,
    'check': within(
      find.byWidgetPredicate((w) => w is BlockView && w.block is TodoLine),
      find.byType(Container),
    ),
    'by name': find.text('박서연'),
    'card': within(card, find.byType(Container)),
    'card icon': within(card, find.byType(Line)),
    'card name': within(card, find.byType(Text)),
  };
}

/// The task list, reached from the header of the home tab.
Future<void> _showTasks(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  TaskQuestion? question,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    tasks: FakeTasks(null, question),
  );
  await tester.tap(find.byTooltip('할 일'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

/// Home with a line held, as the drawing of the held line stands.
Future<void> _showHeld(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  String line = '1월 매장 행사 안내',
}) async {
  await tester.pumpWidget(const SizedBox.shrink());
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    tasks: FakeTasks(),
    // Read, as the drawn line is, so it can be marked unread.
    inbox: FakeInbox(
      InboxList(
        yours: demoInbox.yours,
        rows: [
          for (final row in demoInbox.rows)
            InboxRow(
              id: row.id,
              link: row.link,
              at: row.at,
              what: row.what,
              title: row.title,
              from: row.from,
              org: row.org,
              orgName: row.orgName,
              turn: row.turn,
              read: row.title == line || row.read,
            ),
        ],
      ),
    ),
  );
  await tester.scrollUntilVisible(
    find.text(line),
    200,
    scrollable: find.byType(Scrollable).first,
  );
  await tester.longPress(find.text(line));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  await _loadImages(tester);
}

/// Home of someone in two organizations, with the picker open or not.
Future<void> _showOrgs(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  bool picking = false,
}) async {
  await tester.pumpWidget(const SizedBox.shrink());
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    tasks: FakeTasks()
      ..organizations = const [
        TaskOrg(slug: demoMarker, name: '세움'),
        TaskOrg(slug: 'hanbit', name: '한빛 디자인'),
      ],
    inbox: FakeInbox(),
  );
  await tester.pump(const Duration(seconds: 1));
  if (!picking) return;
  await tester.tap(find.text('모든 조직'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

/// A seat that waits, opened from home.
Future<void> _showSeat(
  WidgetTester tester,
  Phone phone, {
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  bool older = false,
}) async {
  await tester.pumpWidget(const SizedBox.shrink());
  await _show(
    tester,
    phone,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    tasks: FakeTasks(),
    inbox: FakeInbox(),
    seats: FakeSeats(older: older),
  );
  await tester.pump(const Duration(seconds: 1));
  final line = find.textContaining('고객 응대');
  await tester.scrollUntilVisible(
    line,
    200,
    scrollable: find.byType(Scrollable).first,
  );
  await tester.tap(line.first);
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Map<String, Finder> _lineSheetParts() {
  Finder row(String words) =>
      find.ancestor(of: find.text(words), matching: find.byType(InkWell)).first;
  final head = find.byType(BottomSheet);
  Finder inHead(Finder f) => find.descendant(of: head, matching: f);
  return {
    'head face': inHead(find.byType(InitialAvatar)),
    'head title': inHead(find.text('1월 매장 행사 안내')),
    'head time': inHead(find.text('14:25')),
    'tomorrow': row('내일 다시 보기'),
    'tomorrow icon': find.descendant(
      of: row('내일 다시 보기'),
      matching: find.byType(Line),
    ),
    'tomorrow words': find.text('내일 다시 보기'),
    'next week': row('다음 주에 다시 보기'),
    'done': row('완료로 옮기기'),
    'unread': row('읽지 않음으로 표시'),
  };
}

Map<String, Finder> _orgChipParts() => {
  'chip': find
      .ancestor(of: find.text('모든 조직'), matching: find.byType(Container))
      .first,
  'chip name': find.text('모든 조직'),
};

Map<String, Finder> _orgSheetParts() {
  Finder row(String words) => find
      .ancestor(of: find.text(words).last, matching: find.byType(InkWell))
      .first;
  Finder lines(String words) =>
      find.descendant(of: row(words), matching: find.byType(Line));
  return {
    'all': row('모든 조직'),
    'all icon': lines('모든 조직').first,
    'all words': find.text('모든 조직').last,
    'all check': lines('모든 조직').last,
    'first': row('세움'),
    'first mark': find.descendant(
      of: row('세움'),
      matching: find.byType(OrgMark),
    ),
    'second': row('한빛 디자인'),
  };
}

/// The home of the drawing with its message line, then each screen a
/// message is written and read on, saved as it stands.
Future<void> _showMessages(
  WidgetTester tester,
  Phone phone,
  ThemeMode theme,
  double textScale,
  Future<void> Function(String name) save,
) async {
  Future<void> settle() async {
    await _turned(tester);
    await _turned(tester);
    await _loadImages(tester);
  }

  Future<void> tap(Finder finder) async {
    await tester.tap(finder);
    await settle();
  }

  /// The keyboard of the drawing.
  Future<void> keyboard(bool up) async {
    tester.view.viewInsets = FakeViewPadding(bottom: up ? 318 * 2 : 0);
    tester.view.padding = FakeViewPadding(
      top: phone.top * 2,
      bottom: up ? 0 : phone.bottom * 2,
    );
    await settle();
  }

  await _show(
    tester,
    phone,
    tab: AppTab.home,
    theme: theme,
    textScale: textScale,
    host: const UnlinkedHost(),
    tasks: FakeTasks(),
    inbox: FakeInbox(_messageInbox),
    messages: FakeMessages(),
  );
  await save('message-home');
  await tap(find.byTooltip('새 메시지'));
  await keyboard(true);
  await save('message-write-empty');
  await keyboard(false);
  await tap(find.text('받는 이'));
  await save('message-recipients');
  await tap(find.widgetWithText(TextField, '찾기'));
  await keyboard(true);
  await tester.enterText(find.widgetWithText(TextField, '찾기'), '지');
  await settle();
  await save('message-search');
  await tester.enterText(find.widgetWithText(TextField, '찾기'), '없는');
  await settle();
  await save('message-no-name');
  await tester.enterText(find.widgetWithText(TextField, '찾기'), '박');
  await settle();
  await keyboard(false);
  await tap(find.text('박서연'));
  await tester.enterText(
    find.widgetWithText(TextField, '메시지'),
    '1월 10일 행사에 쓸 진열대는 수요일에 도착합니다.\n'
    '도착하면 매장 뒤쪽에 두고 수량만 확인해 주세요.',
  );
  await settle();
  await save('message-written');
  await tap(find.byTooltip('닫기'));
  final line = find.text('금요일 매장 점검은 제가 갑니다');
  await tester.scrollUntilVisible(
    line,
    200,
    scrollable: find.byType(Scrollable).first,
  );
  await tester.ensureVisible(line);
  await settle();
  await save('message-line');
  await tap(line);
  await save('message-read');
  await tap(find.text('박서연에게 답장'));
  await tester.enterText(
    find.byType(TextField),
    '연남점은 새 진열대가 잘 들어갔는지 봐 주세요. 사진도 몇 장 부탁합니다.',
  );
  await keyboard(true);
  await save('message-reply');
  await keyboard(false);
  tester.view.resetViewInsets();
}

final _messageInbox = InboxList(
  yours: demoInbox.yours,
  rows: [
    ...demoInbox.rows.where((row) => row.turn),
    demoInbox.rows.firstWhere((row) => row.what == InboxWhat.mention),
    InboxRow(
      id: 'message',
      link: 'grn:$demoMarker/iam/direct-message/user/park#message=m2',
      at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, 5),
      what: InboxWhat.mail,
      title: '금요일 매장 점검은 제가 갑니다',
      from: const InboxSender('$demoMarker park', '박서연'),
      org: demoMarker,
      orgName: '세움',
    ),
  ],
);

/// The new task of the drawing, with everything set.
Future<void> _showNewTask(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _showTasks(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
  );
  await tester.tap(find.byTooltip('새 할 일'));
  await tester.pumpAndSettle();
  Future<void> tap(Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Finder field(String hint) => find.widgetWithText(TextField, hint);
  await tester.enterText(field('할 일 제목'), '연말 휴무 안내 문구 쓰기');
  await tester.enterText(
    field('내용'),
    '12월 31일부터 1월 2일까지 쉽니다. 매장과 온라인 문의가 언제 다시 '
    '열리는지 넣어 주세요.',
  );
  await tester.pumpAndSettle();
  await tap(find.text('샘').last);
  await tap(find.text('로아').last);
  await tap(find.text('기한'));
  await tap(find.byTooltip('다음 달'));
  await tap(find.bySemanticsLabel('2027년 1월 4일'));
  await tap(find.text('문서'));
  await tap(find.text('휴무 일정'));
  for (final label in ['이대로 써요', '고쳐 주세요']) {
    await tap(find.text('답변 버튼'));
    await tester.enterText(field('버튼 글'), label);
    await tester.pumpAndSettle();
    await tap(find.text('더하기'));
  }
  FocusManager.instance.primaryFocus?.unfocus();
  await tester.pumpAndSettle();
  await _loadImages(tester);
}

Map<String, Finder> _newTaskParts() {
  Finder chip(String label) => find
      .ancestor(of: find.text(label), matching: find.byType(Material))
      .first;
  Finder field(String said) =>
      find.ancestor(of: find.text(said), matching: find.byType(TextField));
  return {
    'close': find.byTooltip('닫기'),
    'make': find
        .descendant(
          of: find.byType(FilledButton),
          matching: find.byType(Material),
        )
        .first,
    'title': field('연말 휴무 안내 문구 쓰기'),
    'text': find.byType(TextField).last,
    'document chip': chip('휴무 일정'),
    'first answer': chip('이대로 써요'),
    'second answer': chip('고쳐 주세요'),
    'org chip': chip('세움'),
    'org name': find.text('세움'),
    'assignee chip': chip('로아'),
    'due chip': chip('1월 4일'),
    'documents': chip('문서'),
    'add answer': chip('답변 버튼'),
  };
}

Map<String, Finder> _assigneeSheetParts() {
  Finder option(String name) => find
      .ancestor(
        of: find.textContaining(name).last,
        matching: find.byType(InkWell),
      )
      .first;
  return {
    'search': find.byWidgetPredicate(
      (w) => w is TextField && w.decoration?.hintText == '찾기',
    ),
    'first': option('샘'),
    'second': option('로아'),
    'first face': find.descendant(
      of: option('샘'),
      matching: find.byType(InitialAvatar),
    ),
  };
}

Map<String, Finder> _dueSheetParts() => {
  'month': find
      .ancestor(of: find.text('2027년 1월'), matching: find.byType(SizedBox))
      .first,
  'sunday': find
      .ancestor(of: find.text('일'), matching: find.byType(Center))
      .first,
  'chosen day': find.descendant(
    of: find.bySemanticsLabel('2027년 1월 4일'),
    matching: find.byType(Container),
  ),
};

Map<String, Finder> _taskParts() {
  Finder row(String title) => find
      .ancestor(of: find.text(title), matching: find.byType(MergeSemantics))
      .first;
  final first = row('결제 재시도 간격 정하기');
  Finder inFirst(Finder finder) => _within(first, finder);
  final chosen = find.text('열린 할 일 9');
  return {
    'header': find
        .ancestor(of: find.byType(BackArrow), matching: find.byType(Container))
        .first,
    'back': find.byType(BackArrow),
    'title': find.text('할 일'),
    'segments': find
        .ancestor(of: chosen, matching: find.byType(DecoratedBox))
        .at(1),
    'chosen': find.ancestor(of: chosen, matching: find.byType(Container)).first,
    'first row': first,
    'second row': row('신제품 소개 글 확인'),
    'face': inFirst(find.byType(BotAvatar)),
    'name': inFirst(find.text('결제 재시도 간격 정하기')),
    'time': inFirst(find.text('14:31')),
    'who': inFirst(find.text('진')),
    'stage': inFirst(find.text('내 차례')),
  };
}

/// A task's question, opened from its row of the list.
Future<void> _showQuestion(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  bool answered = false,
}) async {
  await _showTasks(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    question: answered ? answeredDemoQuestion('2분으로', by: '이지민') : null,
  );
  // As the shell opens it from Home or the Inbox.
  final tasks = tester
      .widget<TaskListScreen>(find.byType(TaskListScreen))
      .tasks;
  unawaited(
    Navigator.of(tester.element(find.byType(TaskListScreen))).push(
      MaterialPageRoute<void>(
        builder: (_) => QuestionScreen(
          tasks: tasks,
          task: (org: demoMarker, id: '$demoMarker 결제 재시도 간격 정하기'),
          now: () => demoNow,
          onOpenTask: (_) {},
        ),
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  await _loadImages(tester);
}

Map<String, Finder> _questionParts() {
  final screen = find.byType(QuestionScreen);
  Finder on(Finder finder) => _within(screen, finder);
  Finder document(String title) => find
      .ancestor(of: find.text(title), matching: find.byType(Container))
      .first;
  Finder button(String label) => find
      .ancestor(of: find.text(label), matching: find.byType(Material))
      .first;
  return {
    'header': find
        .ancestor(
          of: on(find.byType(BackArrow)),
          matching: find.byType(Container),
        )
        .first,
    'back': on(find.byType(BackArrow)),
    'face': on(find.byType(BotAvatar)),
    'name': on(find.textContaining('14:31', findRichText: true)).first,
    'org': on(find.text('세움 개발팀')),
    'question': find.text('재시도 간격을 2분으로 할까요?'),
    'first': button('2분으로'),
    'second': button('30초로'),
    'box': on(find.byType(TextField)),
    'first document': document('결제 실패 기록'),
    'second document': document('결제사 점검 안내'),
    'document icon': _within(document('결제 실패 기록'), find.byType(Line)),
  };
}

Map<String, Finder> _answeredParts() => {
  'check': find.byWidgetPredicate((w) => w is Line && w.icon == LineIcon.check),
  'said': find.text('2분으로'),
  'by': find.text('이지민, 14:33'),
  'first document': find
      .ancestor(of: find.text('결제 실패 기록'), matching: find.byType(Container))
      .first,
};

/// A bot's card or an organization's mail, opened over Home.
Future<void> _showOpened(
  WidgetTester tester,
  Phone phone,
  Widget screen, {
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
  );
  unawaited(
    Navigator.of(tester.element(find.byType(TabShell)))
        .push(MaterialPageRoute<void>(builder: (_) => screen)),
  );
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  await _loadImages(tester);
}

/// The demo's card, its content read from a service that asks to be
/// named.
Widget _cardFromScreen() => _cardScreen(
  FakeCards(
    ChatCard(
      id: demoCard.id,
      kind: demoCard.kind,
      message: demoCard.message,
      revision: demoCard.revision,
      state: demoCard.state,
      at: demoCard.at,
      choices: demoCard.choices,
      from: [CardSource(demoMarker, url: Uri.parse('https://example.com'))],
    ),
  ),
);

Widget _cardScreen([FakeCards? cards]) => CardScreen(
  cards: cards ?? FakeCards(),
  org: demoMarker,
  orgName: '세움',
  bot: demoMarker,
  card: demoCard.id,
  name: '카이',
  look: const BotLook(BotColor.teal, head: BotHeadwear.antenna),
  now: () => demoNow,
);

Widget _mailScreen() => MailScreen(
  mail: const OrgMail(
    subject: '연말 휴무 안내',
    body:
        '12월 31일부터 1월 2일까지 쉽니다.\n\n쉬는 동안 들어온 문의는 카이가 '
        '받아 두고, 1월 3일 아침에 담당자에게 나눕니다. 급한 일은 이지민 '
        '님에게 알려 주세요.',
  ),
  orgName: '세움',
  at: DateTime(demoNow.year, demoNow.month, demoNow.day, 10),
  now: () => demoNow,
  onLink: (_, _) {},
);

Map<String, Finder> _openedParts(Type type) {
  final screen = find.byType(type);
  Finder on(Finder finder) => _within(screen, finder);
  Finder button(String label) => find
      .ancestor(of: find.text(label), matching: find.byType(Material))
      .first;
  Finder box(Finder finder) =>
      find.ancestor(of: finder, matching: find.byType(Container)).first;
  return {
    'header': box(on(find.byType(BackArrow))),
    'back': on(find.byType(BackArrow)),
    if (type == CardScreen) ...{
      'face': on(find.byType(BotAvatar)),
      'name': on(find.textContaining('14:12', findRichText: true)).first,
      'org': on(find.text('세움')),
      'question': find.text(demoCard.message),
      'first': button('문자로'),
      'second': button('메일로'),
      'box': on(find.byType(TextField)),
    } else ...{
      'face': box(on(find.text('세'))),
      'name': on(find.textContaining('10:00', findRichText: true)).first,
      'everyone': on(find.text('모든 구성원')),
      'subject': on(find.text('연말 휴무 안내')),
      'body': on(find.byType(MarkedWords)),
    },
  };
}

Future<void> _save(WidgetTester tester, String name) async {
  final boundary = tester.renderObject<RenderRepaintBoundary>(
    find.byKey(_screen),
  );
  await tester.runAsync(() async {
    final image = await boundary.toImage(pixelRatio: 2);
    final png = await image.toByteData(format: ui.ImageByteFormat.png);
    File('${_out.path}/$name.png').writeAsBytesSync(png!.buffer.asUint8List());
  });
}

/// The account's list is another: the chat list, a chat or the settings.
Future<void> _showDiffer(
  WidgetTester tester,
  Phone phone,
  String state, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: state == 'settings' ? AppTab.home : AppTab.chat,
    host: state == 'chat' ? _OtherWithChats() : const _Other(),
    link: FakeLink(),
    devices: FakeDevices()..state = ListState.other,
  );
  if (state == 'chat') await tester.tap(find.byType(ChatRow).first);
  if (state == 'settings') {
    await tester.tap(find.text('홈'));
    await tester.pump();
    await tester.tap(find.byTooltip('설정'));
  }
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  await _loadImages(tester);
}

class _Other extends UnlinkedHost {
  const _Other();

  @override
  Stream<Home> watchHome() => Stream.value(const OtherListHome());
}

class _OtherWithChats extends FakeHost {
  @override
  Stream<Home> watchHome() => Stream.value(const OtherListHome());
}

Map<String, Finder> _differParts() {
  final box = find
      .ancestor(
        of: find.textContaining('것과 다릅니다').hitTestable(),
        matching: find.byType(DecoratedBox),
      )
      .first;
  return {
    'box': box,
    'words': find.textContaining('것과 다릅니다').hitTestable(),
    'button': _within(
      find.widgetWithText(SmallButton, '다시 연결').hitTestable(),
      find.byType(Container),
    ),
  };
}

Map<String, Finder> _differSettingsParts() => {
  'section': find
      .ancestor(of: find.text('기기'), matching: find.byType(Padding))
      .first,
  ..._differParts(),
  'this row': find
      .ancestor(of: find.text('샘의 iPhone'), matching: find.byType(Container))
      .first,
};

/// The signed-in devices, from the settings, stopped at [state].
Future<void> _showSessions(
  WidgetTester tester,
  Phone phone, {
  String state = '',
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final session = FakeSession()
    ..devicesUnread = state == 'failed'
    ..devicesKept = {if (state == 'kept') 'linux'};
  await _show(
    tester,
    phone,
    tab: AppTab.home,
    session: session,
    size: size,
    theme: theme,
    textScale: textScale,
  );
  Future<void> press(Finder found) async {
    await tester.ensureVisible(found);
    await tester.tap(found);
    await tester.pumpAndSettle();
  }

  await press(find.byTooltip('설정'));
  await press(find.text('로그인한 기기'));
  if (const {'ask', 'done', 'kept'}.contains(state)) {
    await press(find.text('로그아웃').first);
  }
  if (state == 'done' || state == 'kept') {
    await press(find.text('로그아웃').last);
  }
  if (state == 'all') {
    await tester.scrollUntilVisible(
      find.text('다른 기기 모두 로그아웃'),
      200,
      scrollable: find.byType(Scrollable).last,
    );
    await press(find.text('다른 기기 모두 로그아웃'));
  }
}

Finder _sessionRow(String name) =>
    find.ancestor(of: find.text(name), matching: find.byType(Container)).first;

Map<String, Finder> _sessionsParts() => {
  'back': find.byType(BackArrow).last,
  'this row': _sessionRow('이 휴대폰'),
  'icon': _within(_sessionRow('이 휴대폰'), find.byType(Line)),
  'name': find.text('이 휴대폰'),
  'note': find.textContaining(RegExp(r'^(아이폰|안드로이드) 앱$')),
  'section': find
      .ancestor(of: find.text('다른 기기'), matching: find.byType(Padding))
      .first,
  'row': _sessionRow('리눅스 앱'),
  'button': find
      .ancestor(of: find.text('로그아웃').first, matching: find.byType(InkWell))
      .first,
  'all': _sessionRow('다른 기기 모두 로그아웃'),
};

Map<String, Finder> _sessionsAskParts() => {
  'title': find.textContaining('로그아웃할까요'),
  'line': find.textContaining('다시 로그인해야'),
  'cancel': _wideButton('취소'),
  'sign out': find
      .ancestor(of: find.text('로그아웃').last, matching: find.byType(Ink))
      .first,
};

Map<String, Finder> _sessionsDoneParts() => {
  'said': find
      .ancestor(
        of: find.text('리눅스 앱에서 로그아웃했습니다.'),
        matching: find.byType(Padding),
      )
      .first,
  'third row': _sessionRow('맥 앱'),
};

Map<String, Finder> _sessionsFailedParts() => {
  'title': find.textContaining('읽지 못했습니다'),
  'line': find.text('인터넷 연결을 확인해 주세요.'),
  'retry': _wideButton('다시 시도'),
};

/// The ways an account signs in, from the settings; with [remove] the
/// question before one goes, and with [one] a single way.
Future<void> _showWays(
  WidgetTester tester,
  Phone phone, {
  bool remove = false,
  bool one = false,
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final session = FakeSession()
    ..methods = [
      const SignInMethod('google', current: true),
      if (!one) const SignInMethod('apple'),
      if (!one) const SignInMethod('email'),
    ];
  await _show(
    tester,
    phone,
    tab: AppTab.home,
    session: session,
    size: size,
    theme: theme,
    textScale: textScale,
  );
  Future<void> press(Finder found) async {
    await tester.ensureVisible(found);
    await tester.tap(found);
    await tester.pumpAndSettle();
  }

  await press(find.byTooltip('설정'));
  await press(find.text('로그인 방법'));
  if (remove) await press(find.text('연결 해제').first);
  await _loadMarks(tester);
}

/// The steps of connecting a way, stopped at [state]. An iPhone connects
/// Apple and an Android phone Google, as drawn.
Future<void> _showConnect(
  WidgetTester tester,
  Phone phone,
  String state, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final apple = phone.platform == TargetPlatform.iOS;
  final elsewhere = state == 'elsewhere';
  final asked = state == 'ask';
  final session =
      FakeSession(
          ways: apple ? {...SignInWith.values} : {SignInWith.google},
          email: true,
        )
        ..methods = [
          if (elsewhere || (asked && !apple))
            const SignInMethod('email', current: true)
          else
            const SignInMethod('google', current: true),
        ];
  if (elsewhere) session.addRefusals.add(MethodRefusal.elsewhere);
  await _show(
    tester,
    phone,
    tab: AppTab.home,
    session: session,
    size: size,
    theme: theme,
    textScale: textScale,
  );
  Future<void> press(Finder found) async {
    await tester.ensureVisible(found);
    await tester.tap(found);
    await tester.pumpAndSettle();
  }

  await press(find.byTooltip('설정'));
  await press(find.text('로그인 방법'));
  if (asked || elsewhere) {
    final way = elsewhere || !apple ? 'Google' : 'Apple';
    await press(find.bySemanticsLabel('$way 연결'));
    if (elsewhere) await press(find.text('연결'));
  } else {
    await press(find.bySemanticsLabel('이메일 연결'));
    await tester.enterText(find.byType(TextField), 'sam@example.com');
    if (state != 'email') {
      await press(find.text('코드 보내기'));
      await tester.enterText(find.byType(TextField).first, '48291306');
      await tester.enterText(find.byType(TextField).last, 'a' * 16);
      await tester.pump();
    }
    if (state == 'added') await press(find.text('이메일 연결'));
  }
  await _loadMarks(tester);
}

Map<String, Finder> _connectAskParts() => {
  'title': find.textContaining('연결할까요'),
  'line': find.textContaining('다음부터'),
  'connect': _wideButton('연결'),
  'decline': _wideButton('연결하지 않기'),
};

Map<String, Finder> _connectEmailParts() => {
  'title': find.text('이메일 연결'),
  'label': find.text('이메일'),
  'send': _wideButton('코드 보내기'),
};

Map<String, Finder> _connectCodeParts() => {
  'title': find.text('이메일 확인'),
  'address': find.text('sam@example.com'),
  'sent': find.textContaining('코드를 보냈습니다'),
  'code label': find.text('코드'),
  'password label': find.text('새 비밀번호'),
  'connect': _wideButton('이메일 연결'),
};

Map<String, Finder> _connectElsewhereParts() => {
  'title': find.textContaining('연결할 수 없'),
  'line': find.textContaining('합칠'),
  'ok': _wideButton('확인'),
};

Map<String, Finder> _connectAddedParts() => {
  'name': find.text('Google'),
  'second name': find.text('이메일'),
  'note': find
      .ancestor(
        of: find.textContaining('연결했습니다'),
        matching: find.byType(Padding),
      )
      .first,
};

/// The provider's mark is a picture, decoded outside the test's clock.
Future<void> _loadMarks(WidgetTester tester) async {
  for (final image in find.byType(Image).evaluate().toList()) {
    await tester.runAsync(
      () => precacheImage((image.widget as Image).image, image),
    );
  }
  await tester.pumpAndSettle();
}

Map<String, Finder> _waysParts() => {
  'back': find.byType(BackArrow).last,
  'account': find
      .ancestor(of: find.text('계정: 샘'), matching: find.byType(Padding))
      .first,
  'name': find.text('Google'),
  'button': find
      .ancestor(of: find.text('연결 해제').first, matching: find.byType(InkWell))
      .first,
  'second name': find.text('Apple'),
};

Map<String, Finder> _waysRemoveParts() => {
  'title': find.textContaining('해제할까요'),
  'line': find.textContaining('로그아웃됩니다'),
  'cancel': _wideButton('취소'),
  'remove': find
      .ancestor(of: find.text('연결 해제').last, matching: find.byType(Ink))
      .first,
};

Finder _within(Finder of, Finder matching) =>
    find.descendant(of: of, matching: matching).first;

Map<String, Finder> _parts() {
  final row = find.byType(ChatRow).first;
  final face = _within(row, find.byType(BotAvatar));
  return {
    'title': _within(find.byType(ScreenHeader), find.text('채팅')),
    'first row': row,
    'face': face,
    'state dot': _within(face, find.byType(Positioned)),
    'name': _within(row, find.text('로아')),
    'time': _within(row, find.text('14:40')),
    'space mark': _within(row, find.byType(SpaceMark)),
    'preview': _within(row, find.text('내일 회의 자료 초안을 올려 뒀어요.')),
    'question icon': find
        .byWidgetPredicate((w) => w is Line && w.icon == LineIcon.question)
        .first,
    'home tab': find.byKey(const ValueKey(AppTab.home)),
    'chat icon': _within(
      find.byKey(const ValueKey(AppTab.chat)),
      find.byType(Line),
    ),
    'home label': _within(
      find.byKey(const ValueKey(AppTab.home)),
      find.text('홈'),
    ),
    'chat label': _within(
      find.byKey(const ValueKey(AppTab.chat)),
      find.text('채팅'),
    ),
  };
}

final _sendHome = HostHome(
  pcs: [
    PcView(
      '샘의 PC',
      at: demoNow,
      bots: demoHome.pcs.single.bots,
      entries: [demoSend],
      entriesTotal: 1,
    ),
  ],
);

Future<void> _showSend(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    host: FakeHost(home: _sendHome),
  );
  await tester.tap(find.text('메시지를 보내도 될까요?'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  await tester.runAsync(() async {
    for (final element in find.byType(Image).evaluate().toList()) {
      await precacheImage((element.widget as Image).image, element);
    }
  });
  await tester.pump();
}

Map<String, Finder> _homeParts() {
  final card = find.byType(EntryCard);
  final row = find.byType(EntryRow).first;
  Finder button(String said) =>
      find.ancestor(of: find.text(said), matching: find.byType(Ink)).first;
  return {
    'title': _within(find.byType(ScreenHeader), find.text('내 차례')),
    'card': _within(card, find.byType(DecoratedBox)),
    'card face': _within(card, find.byType(BotAvatar)),
    'card name': _within(card, find.text('진')),
    'card time': _within(card, find.text('14:31')),
    'card title': _within(card, find.text('재시도 간격을 정해 주세요')),
    'why': _within(card, find.textContaining('30초면')),
    'first choice': button('2분으로'),
    'second choice': button('30초로'),
    'row': row,
    'row face': _within(row, find.byType(BotAvatar)),
    'row title': _within(row, find.text('온보딩 문구 고르기')),
  };
}

/// The mention of the drawing opened from the home, with the row of the
/// other who wrote in it.
Future<void> _showComment(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  InboxRow row(String from, int minute) => InboxRow(
    id: '$demoMarker $from',
    link: 'grn:$demoMarker/iam/document/p#comment=$demoMarker c2',
    at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, minute),
    what: InboxWhat.mention,
    title: '1월 매장 행사 안내',
    from: InboxSender('$demoMarker $from', from),
    org: demoMarker,
    orgName: '세움',
  );
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    host: FakeHost(home: const HostHome()),
    tasks: FakeTasks(
      const TaskList(open: [], done: [], openCount: 0, doneCount: 0),
    ),
    inbox: FakeInbox(InboxList(rows: [row('이지민', 25), row('박서연', 40)])),
    comments: FakeComments(),
  );
  await tester.tap(find.text('1월 매장 행사 안내'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  await _loadImages(tester);
}

/// The tasks of the drawings of one task, by what a picture is named.
const _drawnTasks = {
  'task-doing': '신제품 소개 글 확인',
  'task-asks': '결제 재시도 간격 정하기',
  'task-done': '고객 문의 정리',
  'task-turn': '1월 행사 포스터 확인',
};

Future<void> _showTask(
  WidgetTester tester,
  Phone phone,
  String title, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final tasks = FakeTasks();
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    tasks: tasks,
    comments: FakeComments(),
  );
  unawaited(
    Navigator.of(tester.element(find.byType(TabShell))).push(
      MaterialPageRoute<void>(
        builder: (_) => TaskScreen(
          tasks: tasks,
          comments: FakeComments(),
          cowork: FakeCowork(),
          task: (org: demoMarker, id: title),
          now: () => demoNow,
        ),
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  await _loadImages(tester);
}

Map<String, Finder> _openTaskParts() {
  final screen = find.byType(TaskScreen);
  // Every match, since several parts here are of one kind.
  Finder on(Finder finder) => find.descendant(of: screen, matching: finder);
  Finder box(String words) => find
      .ancestor(of: on(find.text(words)), matching: find.byType(Container))
      .first;
  Finder words(String part) =>
      on(find.textContaining(part, findRichText: true)).first;
  final faces = on(find.byType(TaskFace));
  final said = on(find.byType(CommentRow));
  Finder saidFace(int index) => _within(
    said.at(index),
    find.byWidgetPredicate(
      (widget) => widget is BotAvatar || widget is InitialAvatar,
    ),
  );
  return {
    'header': find
        .ancestor(
          of: on(find.byType(BackArrow)),
          matching: find.byType(Container),
        )
        .first,
    'back': on(find.byType(BackArrow)),
    'org mark': on(find.byType(OrgMark)),
    'head': find.descendant(
      of: on(find.byType(HeadButton)).first,
      matching: find.byType(InkWell),
    ),
    'more': on(find.byType(IconButton)).first,
    'title': on(find.text('결제 재시도 간격 정하기')),
    'status label': on(find.text('상태')),
    'status': on(find.text('내 차례')),
    'assignee': on(find.text('진')).at(0),
    'glyph': on(find.byType(StageGlyph)),
    'assignee face': faces.at(0),
    'requester face': faces.at(1),
    'due label': on(find.text('기한')),
    'text': words('결제사 점검이'),
    // The card's own box, inside the room over it.
    'card': find
        .descendant(
          of: find
              .ancestor(
                of: on(find.byType(QuestionAnswer)),
                matching: find.byType(Container),
              )
              .first,
          matching: find.byType(DecoratedBox),
        )
        .first,
    'asker face': faces.at(2),
    'asker name': on(find.text('진')).at(1),
    'asker time': on(find.text('14:31')),
    'question': words('재시도 간격을 2분으로'),
    'first button': find
        .ancestor(of: on(find.text('2분으로')), matching: find.byType(InkWell))
        .first,
    'second button': find
        .ancestor(of: on(find.text('30초로')), matching: find.byType(InkWell))
        .first,
    'answer box': on(find.byType(TextField)).first,
    'link button': find.descendant(
      of: on(find.byType(HeadButton)).at(1),
      matching: find.byType(InkWell),
    ),
    'first document': box('결제 실패 기록'),
    'second document': box('결제사 점검 안내'),
    'first face': saidFace(0),
    'first words': words('실패한 건은'),
    'second face': saidFace(1),
    'second words': words('환불 문의가'),
    'box': on(find.byType(TextField)).last,
  };
}

Map<String, Finder> _commentParts() {
  final screen = find.byType(CommentScreen);
  Finder on(Finder finder) => _within(screen, finder);
  // In the list, which the heading's face is not in.
  Finder face(String letter) => find.ancestor(
    of: _within(on(find.byType(ListView)), find.text(letter)),
    matching: find.byType(InitialAvatar),
  );
  return {
    'header': find
        .ancestor(
          of: on(find.byType(BackArrow)),
          matching: find.byType(Container),
        )
        .first,
    'back': on(find.byType(BackArrow)),
    'face': on(find.byType(InitialAvatar)).first,
    'name': on(find.text('박서연 외 1명')),
    'org mark': on(find.byType(SpaceMark)),
    'open': find
        .ancestor(of: on(find.text('문서 열기')), matching: find.byType(InkWell))
        .first,
    'title': on(find.text('1월 매장 행사 안내')),
    'first face': face('이'),
    'first name': on(find.text('이지민')),
    'first time': on(find.text('14:25')),
    'first words': on(find.textContaining('행사 첫날', findRichText: true)),
    'second face': face('박'),
    'second words': on(find.textContaining('포스터도', findRichText: true)),
    'box': on(find.byType(TextField)),
    'hint': on(find.text('댓글로 답장')),
  };
}

/// A task with a comment of the person's own, opened.
Future<FakeTasks> _showWritten(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  bool asked = false,
}) async {
  const id = (org: demoMarker, id: '1월 행사 포스터 확인');
  final base = demoOpenTask(id);
  const sam = TaskPerson('샘');
  final tasks = FakeTasks()
    ..shown = OpenTask(
      key: id,
      orgName: base.orgName,
      title: base.title,
      text: base.text,
      stage: base.stage,
      assignee: asked ? const TaskPerson('박서연') : sam,
      requester: asked ? sam : base.requester,
      due: base.due,
      steps: base.steps,
      assigns: true,
      writes: true,
      deletes: true,
      over: base.over,
      version: 1,
      documents: base.documents,
      people: const [
        Mentionable('person:jin', '진'),
        Mentionable('person:jimin', '이지민'),
      ],
      question: !asked
          ? null
          : TaskQuestion(
              id: 'q',
              by: sam,
              space: demoTaskQuestion.space,
              at: DateTime(demoNow.year, demoNow.month, demoNow.day, 13, 40),
              text: '포스터를 이대로 인쇄해도 될까요?',
              outside: false,
              withdrawal: const Withdrawal(answerer: '박서연', resumes: false),
            ),
    );
  Said said(String id, String name, int minute, String body) => Said(
    id: id,
    name: name,
    at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, minute),
    body: body,
    mine: name == '샘',
  );
  final comments = FakeComments(
    CommentTalk(
      mayReply: true,
      said: [
        said('c1', '이지민', 25, '첫날은 1월 10일로 바뀌었어요.'),
        said('c2', '샘', 32, '첫날만 고치면 됩니다. 주소는 맞아요.'),
      ],
    ),
  );
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    tasks: tasks,
    comments: comments,
  );
  unawaited(
    Navigator.of(tester.element(find.byType(TabShell))).push(
      MaterialPageRoute<void>(
        builder: (_) => TaskScreen(
          tasks: tasks,
          comments: comments,
          cowork: FakeCowork(),
          task: id,
          now: () => demoNow,
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
  await _loadImages(tester);
  return tasks;
}

/// The states of the drawings 3 to 6, by name.
const _writingStates = [
  'more',
  'edit',
  'discard',
  'mine',
  'comment-more',
  'comment-edit',
  'comment-delete',
  'mention',
  'asked',
  'withdraw',
  'share',
];

Future<void> _showWriting(
  WidgetTester tester,
  Phone phone,
  String state, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final tasks = await _showWritten(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    asked: state == 'asked' || state == 'withdraw',
  );
  Future<void> tap(Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Finder mine() => find.byTooltip('댓글 더 보기');
  // With the largest text the comments are not built until scrolled to.
  final below = switch (state) {
    'mention' => find.byType(ReplyBox),
    'asked' || 'withdraw' => find.text('질문 거두기'),
    'mine' || 'comment-more' || 'comment-edit' || 'comment-delete' => mine(),
    _ => null,
  };
  if (below != null) {
    await tester.scrollUntilVisible(
      below,
      200,
      scrollable: find
          .descendant(
            of: find.byType(TaskScreen),
            matching: find.byType(Scrollable),
          )
          .first,
    );
    await tester.pumpAndSettle();
  }
  switch (state) {
    case 'more' || 'edit' || 'discard':
      await tap(find.byTooltip('더 보기'));
      if (state == 'more') break;
      await tap(find.text('제목과 내용 고치기'));
      if (state == 'edit') break;
      await tester.enterText(find.byType(TextField).first, '고친 제목');
      await tester.pumpAndSettle();
      await tap(find.byTooltip('닫기'));
    case 'mine':
      break;
    case 'comment-more' || 'comment-edit' || 'comment-delete':
      await tap(mine().first);
      if (state == 'comment-edit') await tap(find.text('고치기'));
      if (state == 'comment-delete') await tap(find.text('삭제'));
    case 'mention':
      await tester.enterText(find.byType(TextField).last, '주소도 한 번 더 봐 주세요 @');
      await tester.pumpAndSettle();
    case 'withdraw':
      await tap(find.text('질문 거두기'));
    case 'share':
      unawaited(
        askShare(
          tester.element(find.byType(TaskScreen)),
          tasks,
          const TaskShare(
            task: (org: demoMarker, id: 't'),
            assignee: 'a',
            name: '로아',
            documents: [
              TaskDocument('a', '신제품 소개 글'),
              TaskDocument('b', '사양표 2027'),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();
  }
  await _loadImages(tester);
}

Finder _pressed(String words) => find
    .ancestor(of: find.text(words).last, matching: find.byType(InkWell))
    .first;

Finder _row(String words) => find
    .ancestor(of: find.text(words).last, matching: find.byType(Container))
    .first;

Map<String, Finder> _sureParts(String title, String about, String yes) => {
  'title': find.text(title),
  'about': find.textContaining(about),
  'no': _pressed(yes == '버리기' ? '계속 고치기' : '취소'),
  'yes': _pressed(yes),
};

/// The home with what garam holds and nothing on the PC.
Future<void> _showNews(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) => _show(
  tester,
  phone,
  size: size,
  theme: theme,
  textScale: textScale,
  tab: AppTab.home,
  host: FakeHost(home: const HostHome()),
  tasks: FakeTasks(
    const TaskList(open: [], done: [], openCount: 0, doneCount: 0),
  ),
  inbox: FakeInbox(),
);

Map<String, Finder> _newsParts() {
  Finder row(String title) =>
      find.ancestor(of: find.text(title), matching: find.byType(HomeRow));
  final first = row('금요일 회의를 3시로 옮길까요?');
  final second = row('Google 캘린더 일정 수정');
  final task = row('온보딩 문구 고르기');
  final news = row('1월 매장 행사 안내');
  return {
    'row': first,
    'row face': _within(first, find.byType(BotAvatar)),
    'row title': _within(first, find.text('금요일 회의를 3시로 옮길까요?')),
    'row time': _within(first, find.text('14:20')),
    'row kind': _within(first, find.text('질문')),
    'second row': second,
    'second kind': _within(second, find.text('권한 요청')),
    'second mark': _within(second, find.byType(SpaceMark)),
    'task row': task,
    'task kind': _within(task, find.text('새 할 일')),
    'section title': find.text('소식'),
    'section count': _within(
      find.ancestor(of: find.text('소식'), matching: find.byType(Row)).first,
      find.text('3'),
    ),
    'news row': news,
    'news title': _within(news, find.text('1월 매장 행사 안내')),
    'news mark': _within(news, find.byType(SpaceMark)),
    'news kind': _within(news, find.text('멘션')),
    'second news': row('1월 촬영 날짜가 정해졌습니다'),
  };
}

Map<String, Finder> _sendParts() {
  final screen = find.byType(SendScreen);
  Finder button(String said) =>
      find.ancestor(of: find.text(said), matching: find.byType(Ink)).first;
  return {
    'face': _within(screen, find.byType(BotAvatar)),
    'title': _within(screen, find.text('메시지를 보내도 될까요?')),
    'to face': _within(screen, find.byType(InitialAvatar)),
    'to name': _within(screen, find.text('이지민')),
    // The recipient's, not the heading's.
    'space mark': _within(
      find.ancestor(of: find.text('가람'), matching: find.byType(Wrap)).first,
      find.byType(SpaceMark),
    ),
    'space': _within(screen, find.text('가람')),
    'body': find
        .ancestor(
          of: find.textContaining('지민 님'),
          matching: find.byType(Container),
        )
        .first,
    'refuse': button('보내지 않기'),
    'send': button('보내기'),
  };
}

/// The chat of the drawing, its PC off and the last words held.
Future<void> _showChat(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final host = FakeHost(pcOn: false);
  await host.send(demoChats[1].id, '내일 아침에 실패한 건수 알려 줘');
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    host: host,
  );
  await tester.tap(find.text('진'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  await tester.runAsync(() async {
    for (final element in find.byType(Image).evaluate().toList()) {
      await precacheImage((element.widget as Image).image, element);
    }
  });
  await tester.pump();
}

final _kept = <ChatEntry>[
  const OwnerWords('a', '이번 주 일정을 정리해 줘.'),
  BotReply(
    'b',
    '회의 네 개와 마감 두 개가 있습니다. 목요일 오후가 가장 바쁩니다.',
    at: DateTime(demoNow.year, demoNow.month, demoNow.day, 11, 20),
  ),
  const StaysOnHost('c'),
  const OwnerWords('d', '목요일 회의 하나를 금요일로 옮겨 줘.'),
  BotReply(
    'e',
    '디자인 회의를 금요일 10시로 옮겼습니다.',
    at: DateTime(demoNow.year, demoNow.month, demoNow.day, 14, 36),
  ),
];

/// A chat that holds something read on the PC alone.
Future<void> _showKept(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    host: FakeHost(entries: _kept),
  );
  await tester.tap(find.text('진'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Map<String, Finder> _keptParts() {
  Finder bubble(String said) => find
      .ancestor(of: find.text(said), matching: find.byType(DecoratedBox))
      .first;
  final said = find.text('PC에서만 볼 수 있는 대화가 있습니다');
  return {
    'earlier bubble': bubble('이번 주 일정을 정리해 줘.'),
    'earlier time': find.text('11:20'),
    'line': find
        .ancestor(of: said, matching: find.byType(ConstrainedBox))
        .first,
    'later bubble': bubble('목요일 회의 하나를 금요일로 옮겨 줘.'),
    'later time': find.text('14:36'),
  };
}

Future<void> _showSettings(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    // The drawing has the lock on; this one lets the person through.
    lock: FakeLock(),
  );
  await tester.tap(find.byTooltip('설정'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Map<String, Finder> _settingsParts() {
  final screen = find.byType(SettingsScreen);
  final row = find.ancestor(
    of: find.text('앱 잠금'),
    matching: find.byType(InkWell),
  );
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': _within(screen, find.text('설정')),
    'section': find
        .ancestor(of: find.text('보안'), matching: find.byType(Padding))
        .first,
    'row': row,
    'switch': _within(row, find.byType(AnimatedContainer)),
    'name': find.text('앱 잠금'),
    'note': find.text('앱을 열 때 본인을 확인합니다'),
  };
}

/// Asking for a code (0), the code and the new password (1), or an
/// account made with Apple or Google (2), or an address with none (3).
Future<void> _showForgot(
  WidgetTester tester,
  Phone phone,
  int screen, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final way = phone.platform == TargetPlatform.iOS
      ? SignInWith.apple
      : SignInWith.google;
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    session: FakeSession(signedIn: false, email: true, ways: {way})
      ..codeRefusal = switch (screen) {
        2 => SignInRefusal.elsewhere,
        3 => SignInRefusal.accountAbsent,
        _ => null,
      }
      // The drawing's account is Apple's, which Android has no button
      // for.
      ..accounts = {SignInWith.apple},
  );
  Future<void> press(Finder found) async {
    await tester.ensureVisible(found);
    await tester.tap(found);
    await tester.pumpAndSettle();
  }

  await press(find.text('비밀번호로 로그인'));
  await press(find.text('비밀번호를 잊었나요?'));
  if (screen == 0) return;
  await tester.enterText(find.byType(TextField), 'sam@example.com');
  await press(find.byType(WideButton));
  if (screen == 1) {
    FocusManager.instance.primaryFocus?.unfocus();
    await tester.pumpAndSettle();
    return;
  }
  await tester.enterText(find.byType(TextField).first, '48291306');
  await tester.enterText(find.byType(TextField).last, 'a long password here');
  FocusManager.instance.primaryFocus?.unfocus();
  await tester.pumpAndSettle();
  await press(find.byType(WideButton));
}

Finder _linkOf(String words) =>
    find.ancestor(of: find.text(words), matching: find.byType(InkWell)).first;

Map<String, Finder> _forgotParts() => {
  'title': find.text('비밀번호를 잊었나요?').last,
  'email label': find.text('이메일'),
  'email field': _fieldAt(0),
  'button': find.byType(WideButton),
  'back link': _linkOf('로그인으로 돌아가기'),
};

Map<String, Finder> _resetParts() => {
  'title': find.text('비밀번호를 잊었나요?').last,
  'email': find.text('sam@example.com'),
  'sent': find.textContaining('코드를 보냈습니다'),
  'hint': find.textContaining('가입했다면'),
  'code label': find.text('코드'),
  'code field': _fieldAt(0),
  'password label': find.text('새 비밀번호'),
  'password field': _fieldAt(1),
  'button': find.byType(WideButton),
  'again': _linkOf('다시 보내기'),
  'other': _linkOf('다른 이메일 쓰기'),
};

Map<String, Finder> _resetElsewhereParts() => {
  'title': find.text('이미 계정이 있습니다'),
  'email': find.text('sam@example.com'),
  'say': find.textContaining('Apple로 만든'),
  if (find.byType(AppleButton).evaluate().isNotEmpty)
    'provider': find.byType(AppleButton),
  if (find.text('로그인으로 돌아가기').evaluate().isNotEmpty)
    'back link': _linkOf('로그인으로 돌아가기'),
};

/// The licences the pictures list, the one opened being the drawing's.
Stream<LicenseEntry> _licenceSamples() async* {
  for (final name in [
    'async',
    'characters',
    'clock',
    'collection',
    'ffi',
    'file',
    'flutter',
    'flutter_markdown_plus',
    'flutter_secure_storage',
    'google_sign_in',
    'http',
    'intl',
  ]) {
    yield LicenseEntryWithLineBreaks([name], 'Sample.');
  }
  yield const LicenseEntryWithLineBreaks([
    'crypto',
  ], 'Copyright 2015, the Dart project authors.\n\nSample.');
}

/// The end of the settings (0), the licences (1) or one licence (2).
Future<void> _showAbout(
  WidgetTester tester,
  Phone phone,
  int screen, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  // Both are a test's run, though not under test/.
  // ignore: invalid_use_of_visible_for_testing_member
  PackageInfo.setMockInitialValues(
    appName: 'garam',
    packageName: 'sh.garam.mobile',
    version: '0.1.0',
    buildNumber: '1',
    buildSignature: '',
  );
  // ignore: invalid_use_of_visible_for_testing_member
  LicenseRegistry.reset();
  LicenseRegistry.addLicense(_licenceSamples);
  await _showSettings(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
  );
  final list = find
      .descendant(
        of: find.byType(SettingsScreen),
        matching: find.byType(Scrollable),
      )
      .first;
  final position = tester.state<ScrollableState>(list).position;
  // A lazy list learns its end as it is scrolled to.
  for (var i = 0; i < 3; i++) {
    position.jumpTo(position.maxScrollExtent);
    await tester.pump();
  }
  if (screen == 0) return;
  await tester.tap(find.text('오픈소스 라이선스'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
  if (screen == 1) return;
  await tester.scrollUntilVisible(
    find.text('crypto'),
    -100,
    scrollable: find.byType(Scrollable).last,
  );
  await tester.tap(find.text('crypto'));
  await tester.pump();
  await tester.pump(const Duration(seconds: 1));
}

Finder _rowOf(String text) =>
    find.ancestor(of: find.text(text), matching: find.byType(InkWell)).first;

Map<String, Finder> _aboutParts() => {
  'section': find
      .ancestor(of: find.text('정보'), matching: find.byType(Padding))
      .first,
  'terms row': _rowOf('이용약관'),
  'name': find.text('이용약관'),
  'chevron': _within(_rowOf('이용약관'), find.byType(Line)),
  'licences row': _rowOf('오픈소스 라이선스'),
  'version name': find.text('버전'),
  'version': find.text('0.1.0'),
};

Map<String, Finder> _licencesParts() => {
  'title': find.text('오픈소스 라이선스').last,
  'first row': _rowOf('async'),
  'name': find.text('async'),
  'chevron': _within(_rowOf('async'), find.byType(Line)),
};

Map<String, Finder> _licenceParts() => {
  'title': find.text('crypto').last,
  'first paragraph': find.text('Copyright 2015, the Dart project authors.'),
};

/// The password screen of the drawing: a wrong password just refused.
Future<void> _showPassword(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    session: FakeSession(signedIn: false, refusal: SignInRefusal.wrong),
  );
  await tester.tap(find.text('비밀번호로 로그인'));
  await tester.pumpAndSettle();
  await tester.enterText(find.byType(TextField).first, 'sam@example.com');
  await tester.enterText(find.byType(TextField).last, 'a long password');
  await tester.ensureVisible(find.byType(WideButton));
  await tester.tap(find.byType(WideButton));
  await tester.pumpAndSettle();
  FocusManager.instance.primaryFocus?.unfocus();
  await tester.pumpAndSettle();
}

Map<String, Finder> _passwordParts() {
  final screen = find.byType(PasswordScreen);
  Finder field(int at) => find
      .ancestor(
        of: find.byType(TextField).at(at),
        matching: find.byType(Container),
      )
      .first;
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': find.text('garam에 로그인'),
    'name label': find.text('이메일 또는 사용자 이름'),
    'name field': field(0),
    'password label': find.text('비밀번호'),
    'password field': field(1),
    'reveal': find
        .ancestor(
          of: find.byWidgetPredicate(
            (w) => w is Line && w.icon == LineIcon.eye,
          ),
          matching: find.byType(SizedBox),
        )
        .first,
    'refusal': find.text('이메일이나 비밀번호가 맞지 않습니다.'),
    'button': find.byType(WideButton),
  };
}

/// Presses what [finder] names, scrolled to where it can be pressed.
Future<void> _press(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

/// The screen that makes an account, under an address or a username. A
/// [refused] one was pressed with a bad address and the terms unchecked.
Future<void> _showRegister(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  bool email = true,
  bool refused = false,
  SignInRefusal? codeRefusal,
  Set<SignInWith> accounts = const {},
}) async {
  final apple = phone.platform == TargetPlatform.iOS;
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    session:
        FakeSession(
            signedIn: false,
            ways: apple ? {...SignInWith.values} : {SignInWith.google},
            email: email,
          )
          ..codeRefusal = codeRefusal
          ..accounts = accounts,
  );
  await _press(tester, find.text('계정 만들기'));
  if (!refused) return;
  final fields = find.byType(TextField);
  await tester.enterText(fields.at(0), 'sam@');
  await tester.enterText(fields.at(1), 'a password long enough');
  await tester.enterText(fields.at(2), '샘');
  await _press(tester, find.byType(TickRow).first);
  await _press(tester, find.widgetWithText(WideButton, '계정 만들기'));
  FocusManager.instance.primaryFocus?.unfocus();
  await tester.pumpAndSettle();
}

/// The mailed code, refused with [refusal] where one is given.
Future<void> _showCode(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  SignInRefusal? refusal,
  Set<SignInWith> accounts = const {},
}) async {
  await _showRegister(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    codeRefusal: refusal,
    accounts: accounts,
  );
  final fields = find.byType(TextField);
  await tester.enterText(fields.at(0), 'sam@example.com');
  await tester.enterText(fields.at(1), 'a password long enough');
  await tester.enterText(fields.at(2), '샘');
  await _press(tester, find.byType(TickRow).first);
  // Beside the link within its words.
  await _press(
    tester,
    find
        .descendant(
          of: find.byType(TickRow).last,
          matching: find.byType(Container),
        )
        .first,
  );
  await _press(tester, find.widgetWithText(WideButton, '계정 만들기'));
  if (refusal != null) {
    await tester.enterText(find.byType(TextField), '12345678');
    await _press(tester, find.widgetWithText(WideButton, '확인'));
  }
  FocusManager.instance.primaryFocus?.unfocus();
  await tester.pumpAndSettle();
}

Finder _fieldAt(int at) => find
    .ancestor(
      of: find.byType(TextField).at(at),
      matching: find.byType(Container),
    )
    .first;

Map<String, Finder> _registerParts() {
  final screen = find.byType(RegisterScreen);
  Finder row(int at) => find.byType(TickRow).at(at);
  Finder box(int at) => _within(row(at), find.byType(Container));
  final byEmail = find.text('이름').evaluate().isNotEmpty;
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': find.text('계정 만들기').first,
    'apple': find.byType(AppleButton),
    'google': _button('Google 계정으로 계속하기'),
    'or': find.ancestor(of: find.text('또는'), matching: find.byType(Row)).first,
    'name label': find.text(byEmail ? '이메일' : '사용자 이름'),
    'name field': _fieldAt(0),
    'name error': find.text('name@example.com 같은 이메일 주소를 입력하세요.'),
    'password label': find.text('비밀번호'),
    'password field': _fieldAt(1),
    'reveal': find
        .ancestor(
          of: find.byWidgetPredicate(
            (w) => w is Line && w.icon == LineIcon.eye,
          ),
          matching: find.byType(SizedBox),
        )
        .first,
    'nickname label': find.text('이름'),
    if (byEmail) 'nickname field': _fieldAt(2),
    'age row': row(0),
    'age box': box(0),
    'age words': find.text('만 14세 이상입니다'),
    'terms row': row(1),
    'terms box': box(1),
    'terms error': find.text('이용약관에 동의해야 계정을 만들 수 있습니다.'),
    'button': _button('계정 만들기'),
    'again': find.byType(FormAside),
    'privacy': _around('개인정보 처리방침'),
  };
}

Map<String, Finder> _codeParts() {
  final screen = find.byType(CodeScreen);
  Finder link(String said) => _around(said);
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': find.byWidgetPredicate(
      (w) => w is Text && (w.data == '이메일 확인' || w.data == '이미 계정이 있습니다'),
    ),
    'email': find.text('sam@example.com'),
    'sent': find.textContaining('코드를 보냈습니다'),
    'code label': find.text('코드'),
    'code field': find
        .ancestor(of: find.byType(TextField), matching: find.byType(Container))
        .first,
    'error': find.textContaining('코드가 맞지 않거나'),
    'question': find.textContaining('방금 적은 비밀번호'),
    'made with': find.textContaining('만든 계정입니다'),
    'google': _button('Google 계정으로 로그인'),
    'separate': _button('새 계정 만들기'),
    'button': find.byType(WideButton).first,
    'cancel': _button('취소'),
    'resend': link('다시 보내기'),
    'other email': link('다른 이메일 쓰기'),
  };
}

/// The first screen: Apple and Google on an iPhone, and on Android a
/// sign-in that did not finish.
const _asked = AccountDeletion(nickname: '샘', offered: true, connections: 2);

const _miru = (slug: 'miru', name: '미루 스튜디오');

FakeSession _deletionSession(Phone phone, AccountDeletion account) =>
    FakeSession(
      account: account,
      ways: phone.platform == TargetPlatform.iOS
          ? {...SignInWith.values}
          : {SignInWith.google},
    )..member = true;

/// Settings, then each screen on the way to asking for the deletion.
Future<void> _showDeletion(
  WidgetTester tester,
  Phone phone, {
  required bool signedIn,
  AccountDeletion account = _asked,
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    session: _deletionSession(phone, account),
  );
  Future<void> press(Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  await tester.tap(find.byTooltip('설정'));
  await tester.pumpAndSettle();
  await tester.scrollUntilVisible(
    find.text('계정 삭제'),
    200,
    scrollable: find.byType(Scrollable).last,
  );
  await press(find.text('계정 삭제'));
  if (signedIn) {
    await press(find.text('비밀번호로 로그인'));
    await tester.enterText(find.byType(TextField).first, 'sam');
    await tester.enterText(find.byType(TextField).last, 'a password');
    await press(find.text('로그인'));
  }
}

Future<void> _showClosing(
  WidgetTester tester,
  Phone phone, {
  bool held = false,
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    session: _deletionSession(
      phone,
      AccountDeletion(
        nickname: '샘',
        offered: true,
        // Held once its day is past; otherwise as the drawing dates it.
        dueAt: held ? DateTime(2026, 12, 20) : DateTime(2027, 1, 4, 12),
        handOver: held ? const [_miru] : const [],
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Map<String, Finder> _deletionParts() {
  Finder button(String label) =>
      find.widgetWithText(WideButton, label, skipOffstage: true).last;
  Finder starting(String words) => find.textContaining(words).first;
  return {
    'back': find.byType(BackArrow).last,
    'title': find.byWidgetPredicate(
      (w) => w is Text && w.style?.fontSize == FormMeasures.title.size,
    ),
    'subtitle': starting('다시 로그인하면'),
    'google': button('Google 계정으로 로그인'),
    'password': button('비밀번호로 로그인'),
    'account': starting('계정: '),
    'line': find.byWidgetPredicate(
      (w) =>
          w is Text &&
          (w.data!.startsWith('지금 모든') || w.data!.startsWith('먼저')),
    ),
    'keep': starting('7일 안에'),
    'services': starting('연결한 서비스'),
    'stays': starting('조직에 쓴'),
    'pages': starting('조직에서 나만'),
    'pc': starting('PC에 있는'),
    'cancel': button('취소'),
    'delete': button('삭제'),
    'hand over': button('소유권 넘기기'),
    'mark': find.byType(SpaceMark),
    'org': find.text(_miru.name),
    'ask': starting('계정을 유지하고'),
    'sign out': button('로그아웃'),
  };
}

Future<void> _showStart(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final apple = phone.platform == TargetPlatform.iOS;
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    session: FakeSession(
      signedIn: false,
      ways: apple ? {...SignInWith.values} : {SignInWith.google},
      refusal: apple ? null : SignInRefusal.expired,
    ),
  );
  if (apple) return;
  await tester.ensureVisible(find.text('Google 계정으로 로그인'));
  await tester.tap(find.text('Google 계정으로 로그인'));
  await tester.pumpAndSettle();
}

Future<void> _showOffline(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) => _show(
  tester,
  phone,
  size: size,
  theme: theme,
  textScale: textScale,
  session: FakeSession(signedIn: false, unreached: true),
);

/// The confirmation of age of the drawing: pressed before it was given.
Future<void> _showAge(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    session: FakeSession(signedIn: false, unmade: '샘'),
  );
  await tester.ensureVisible(find.text('Google 계정으로 로그인'));
  await tester.tap(find.text('Google 계정으로 로그인'));
  await tester.pumpAndSettle();
  final create = find.byType(WideButton).last;
  await tester.ensureVisible(create);
  await tester.tap(create);
  await tester.pumpAndSettle();
}

Finder _button(String label) => find.widgetWithText(WideButton, label);

Finder _around(String said) => find
    .ancestor(of: find.text(said), matching: find.byType(ConstrainedBox))
    .first;

Map<String, Finder> _startParts() {
  return {
    'wordmark': find.byType(Wordmark),
    'apple': find.byType(AppleButton),
    'refusal': find
        .ancestor(
          of: find.textContaining('로그인이 끝나지 않았습니다'),
          matching: find.byType(Padding),
        )
        .first,
    'google': _button('Google 계정으로 로그인'),
    'google mark': find.byWidgetPredicate((w) => w is Image && w.width == 22),
    'password': _button('비밀번호로 로그인'),
    'create': _around('계정 만들기'),
    'privacy': _around('개인정보'),
    'terms': _around('약관'),
  };
}

Map<String, Finder> _offlineParts() => {
  'wordmark': find.byType(Wordmark),
  'title': find.textContaining('지금은 garam에'),
  'body': find.textContaining('로그인 화면을 열 수 없습니다'),
  'retry': find.byType(WideButton),
};

Map<String, Finder> _ageParts() {
  final screen = find.byType(AgeScreen);
  final row = find
      .ancestor(of: find.text('만 14세 이상입니다'), matching: find.byType(Row))
      .first;
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': find.text('계정 만들기').first,
    'name': find.text('계정: 샘'),
    'row': _around('만 14세 이상입니다'),
    'box': _within(row, find.byType(Container)),
    'error': find.textContaining('만 14세 이상인지'),
    'button': _within(screen, find.byType(WideButton)),
    'consent': find.textContaining('계정을 만들면', findRichText: true),
    'again': _around('로그인'),
  };
}

/// The rows are found by what they say: above the centre of the scroll
/// the latest is first in the tree.
Map<String, Finder> _chatParts() {
  final header = find.byType(ChatHeader);
  final composer = find.byType(Composer);
  final reply = find.ancestor(
    of: find.text('14:33'),
    matching: find.byType(ReplyView),
  );
  Finder bubble(String said) => find
      .ancestor(of: find.text(said), matching: find.byType(DecoratedBox))
      .first;
  return {
    'header': header,
    'work': find
        .ancestor(of: find.text('작업 4개'), matching: find.byType(Row))
        .first,
    'work time': find.text('1분 20초'),
    'back': _within(header, find.byType(InkResponse)),
    'face': _within(header, find.byType(BotAvatar)),
    'name': _within(header, find.text('진')),
    'second line': _within(header, find.text('샘의 PC 꺼짐')),
    'earlier bubble': bubble('2분으로 해 줘.'),
    'time': _within(reply, find.text('14:33')),
    'copy': _within(reply, find.byType(InkResponse)),
    'last bubble': bubble('내일 아침에 실패한 건수 알려 줘'),
    'status': find.text('PC가 켜지면 보냅니다'),
    'composer': _within(composer, find.byType(DecoratedBox)),
    'send': find
        .descendant(of: composer, matching: find.byType(GestureDetector))
        .last,
  };
}

/// A step of linking a phone to a PC, by its place in the order they
/// come: start, scan, confirm and done.
Future<void> _showLink(
  WidgetTester tester,
  Phone phone,
  int step, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  bool onPhone = false,
  DevicesPort? devices,
  FakeLink? link,
}) async {
  link ??= FakeLink(pcName: onPhone ? '샘의 Galaxy' : '샘의 PC', onPhone: onPhone);
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    host: const UnlinkedHost(),
    link: link,
    devices: devices,
  );
  await tester.pumpAndSettle();
  await _press(tester, find.text('PC 연결하기'));
  if (step > 0) await _press(tester, find.text('QR 찍기'));
  if (step > 1) {
    link.see!('code');
    await tester.pumpAndSettle();
  }
  if (step > 2) await _press(tester, find.text('연결'));
  await tester.runAsync(() async {
    for (final element in find.byType(Image).evaluate().toList()) {
      await precacheImage((element.widget as Image).image, element);
    }
  });
  await tester.pump();
}

/// A new list of devices: the question before it, or with [done] what
/// follows it.
Future<void> _showStartOver(
  WidgetTester tester,
  Phone phone, {
  bool done = false,
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _showLink(
    tester,
    phone,
    0,
    size: size,
    theme: theme,
    textScale: textScale,
    devices: FakeDevices(now: demoNow),
    // With no list yet, nothing is signed in for before it is begun.
    link: FakeLink()..hasList = !done,
  );
  await _press(tester, find.text('쓰던 기기가 하나도 없어요'));
  if (done) await _press(tester, find.text('새로 시작'));
}

/// The question once the list was asked for: still under way with
/// [error] null, else as that answer leaves it.
Future<void> _showStartOverCame(
  WidgetTester tester,
  Phone phone, {
  Exception? error,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  final link = FakeLink()
    ..hasList = false
    ..startFails = error
    ..waits = error == null ? Completer<void>() : null;
  await _showLink(
    tester,
    phone,
    0,
    theme: theme,
    textScale: textScale,
    link: link,
  );
  await _press(tester, find.text('쓰던 기기가 하나도 없어요'));
  await tester.ensureVisible(find.text('새로 시작'));
  await tester.tap(find.text('새로 시작'));
  for (var frame = 0; frame < 5; frame++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

Map<String, Finder> _startOverParts() => {
  'title': find.textContaining('새로 시작할까요'),
  'easier': find.textContaining('편이 쉽습니다'),
  'pcs': find.textContaining('다시 연결해야'),
  'chats': find.textContaining('그대로 있습니다'),
  'waiting': find.textContaining('지워집니다'),
  'cancel': _wideButton('취소'),
  'start': _wideButton('새로 시작'),
};

Map<String, Finder> _startDoneParts() => {
  'screen': _within(find.byType(PcDrawing), find.byType(Container)),
  'code': _within(find.byType(PcDrawing), find.byType(CustomPaint)),
  'title': find.text('새 목록을 만들었습니다'),
  'line': find.textContaining('새 목록에 연결'),
  'scan': _wideButton('QR 찍기'),
  'later': find.ancestor(
    of: find.text('나중에'),
    matching: find.byType(LinkWords),
  ),
};

Finder _wideButton(String said) =>
    find.ancestor(of: find.text(said), matching: find.byType(Ink)).first;

Map<String, Finder> _linkStartParts() => {
  'none': find.byType(LinkWords),
  'back': find.byType(BackArrow),
  'screen': _within(find.byType(PcDrawing), find.byType(Container)),
  'says': find.text('휴대폰으로 찍어 주세요'),
  'code': _within(find.byType(PcDrawing), find.byType(CustomPaint)),
  'title': find.textContaining('찍어 주세요').last,
  'line': find.textContaining('PC는 설정의 기기에서'),
  'scan': _wideButton('QR 찍기'),
};

Map<String, Finder> _linkConfirmParts() {
  final screen = find.byType(LinkConfirmScreen);
  final icon = _within(screen, find.byType(Line).last);
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'tile': find.ancestor(of: icon, matching: find.byType(DecoratedBox)).first,
    'icon': icon,
    'title': find.text('샘의 PC와 연결할까요?'),
    'line': find.text('PC에서도 허용을 눌러 주세요.'),
    'cancel': _wideButton('취소'),
    'connect': _wideButton('연결'),
  };
}

Map<String, Finder> _linkPhoneParts() => {
  ..._linkConfirmParts(),
  'title': find.textContaining('연결할까요?'),
  'line': find.text('쓰던 휴대폰에서도 허용을 눌러 주세요.'),
};

Map<String, Finder> _addPhoneCodeParts() {
  final screen = find.byType(AddShowScreen);
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': find.text('새 휴대폰으로 찍어 주세요'),
    'how': find.textContaining('로그인한 뒤'),
    'card': find.byType(QrCard),
    'left': find.textContaining('남음'),
    'cancel': _wideButton('취소'),
  };
}

Map<String, Finder> _addPhoneLateParts() {
  final screen = find.byType(AddStopScreen);
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': find.textContaining('멈췄습니다'),
    'then': find.text('다시 시작하면 새 QR이 나옵니다.'),
    'close': _wideButton('닫기'),
    'again': _wideButton('다시 시작'),
  };
}

Map<String, Finder> _addNumLinkParts() => {
  'link': find.ancestor(
    of: find.text('숫자로 연결'),
    matching: find.byType(TextButton),
  ),
};

Map<String, Finder> _addNumParts() {
  final screen = find.byType(NumberEntryScreen);
  final cells = find.descendant(of: screen, matching: find.byType(Container));
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': find.textContaining('적어 주세요'),
    'line': find.textContaining('누르면 나옵니다'),
    'first cell': cells.at(0),
    'third cell': cells.at(2),
    'fourth cell': cells.at(3),
    'last cell': cells.at(5),
  };
}

Map<String, Finder> _addNumShowParts() {
  final screen = find.byType(NumberShowScreen);
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'title': find.textContaining('적어 주세요'),
    'line': find.textContaining('적은 뒤'),
    'first': find.text('706'),
    'second': find.text('254'),
    'left': find.textContaining('남음'),
    'cancel': _wideButton('취소'),
    'next': _wideButton('다음'),
  };
}

Map<String, Finder> _addNumStopParts() => {
  'title': find.textContaining(RegExp('멈췄습니다|틀렸습니다')),
  'then': find.textContaining(RegExp('다시 시작해|다시 할 수')),
  'close': _wideButton('닫기'),
  if (find.text('다시 시작').evaluate().isNotEmpty) 'again': _wideButton('다시 시작'),
};

Map<String, Finder> _linkDoneParts() {
  Finder face(int at) =>
      _within(find.byType(Crew), find.byType(OverflowBox).at(at));
  return {
    'side face': _within(face(0), find.byType(Image)),
    'large face': _within(face(1), find.byType(Image)),
    'title': find.text('샘의 PC와 연결했습니다'),
    'begin': _wideButton('시작하기'),
  };
}

Map<String, Finder> _linkScanParts() => {
  'close': find
      .ancestor(
        of: find.byWidgetPredicate(
          (w) => w is Line && w.icon == LineIcon.close,
        ),
        matching: find.byType(SizedBox),
      )
      .first,
  'frame': find.byWidgetPredicate(
    (w) => w is CustomPaint && w.size == const Size.square(220),
  ),
  'aim': find.text('쓰던 PC나 휴대폰의 QR을 맞춰 주세요'),
};

const _deviceStates = [
  'settings',
  'removed',
  'remove',
  'add-kind',
  'add-phone-code',
  'add-phone-confirm',
  'add-phone-done',
  'add-phone-late',
  'add-scan',
  'add-confirm',
  'add-done',
  'add-num',
  'add-num-ok',
  'add-num-wrong',
  'add-num-late',
  'add-num-blocked',
];

/// The devices in the settings and allowing a new PC, by the states of
/// [_deviceStates].
Future<void> _showDevices(
  WidgetTester tester,
  Phone phone,
  String state, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
  NoticesPort? notices,
}) async {
  final devices = FakeDevices(now: demoNow);
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    lock: FakeLock(),
    devices: devices,
    notices: notices,
  );
  await tester.tap(find.byTooltip('설정'));
  await tester.pumpAndSettle();
  if (state == 'removed' || state == 'remove') {
    await _press(tester, find.text('빼기').last);
    if (state == 'removed') await _press(tester, find.text('빼기').last);
    // Pressing brought the button into view; the drawing is of the top.
    if (textScale == 1) {
      tester
          .state<ScrollableState>(find.byType(Scrollable).last)
          .position
          .jumpTo(0);
      await tester.pumpAndSettle();
    }
  }
  if (state.startsWith('add')) {
    await _press(tester, find.text('기기 더하기'));
    if (state == 'add-kind') return;
    if (state.startsWith('add-phone')) {
      await _press(tester, find.text('휴대폰'));
      if (state == 'add-phone-late') {
        devices.shown.completeError(AddTimedOut());
        devices.shown = Completer();
      } else if (state != 'add-phone-code') {
        devices.scanShown();
      }
      await tester.pumpAndSettle();
      if (state == 'add-phone-done') await _press(tester, find.text('허용'));
      return;
    }
    await _press(tester, find.text('PC'));
    if (state.startsWith('add-num')) {
      final step = state.replaceFirst('add-', '');
      devices.blocked = step == 'num-blocked';
      await _press(tester, find.text('숫자로 연결'));
      if (step == 'num-late') {
        devices.over = AddTimedOut();
        await tester.pump(const Duration(seconds: 1));
        await tester.pumpAndSettle();
      }
      if (step == 'num-ok' || step == 'num-wrong') {
        devices.remains = const Duration(minutes: 1, seconds: 24);
        await tester.enterText(
          find.byType(TextField),
          step == 'num-ok' ? FakeDevices.newNumber : '111111',
        );
        await tester.pumpAndSettle();
      }
      return;
    }
    if (!state.endsWith('scan')) {
      devices.see!('code');
      await tester.pumpAndSettle();
    }
    if (state.endsWith('done')) await _press(tester, find.text('허용'));
  }
}

/// Asking whether to be told of new messages, as Android 11 and 12 do.
Future<void> _showNotifyAsk(
  WidgetTester tester,
  Phone phone, {
  Size? size,
  ThemeMode theme = ThemeMode.light,
  double textScale = 1,
}) async {
  await _show(
    tester,
    phone,
    size: size,
    theme: theme,
    textScale: textScale,
    tab: AppTab.home,
    notices: FakeNotices(due: true),
  );
  await tester.pump(const Duration(seconds: 1));
}

Map<String, Finder> _notifyAskParts() {
  final screen = find.byType(NotifyAskScreen);
  Finder button(String label) => find
      .ancestor(of: find.text(label), matching: find.byType(ConstrainedBox))
      .first;
  return {
    'tile': _within(find.byType(PageTile), find.byType(DecoratedBox)),
    'icon': _within(screen, find.byType(Line)),
    'title': find.text('알림을 받을까요?'),
    'line': find.textContaining('새 메시지가 오면'),
    'decline': button('받지 않기'),
    'accept': button('받기'),
  };
}

Map<String, Finder> _noticeRowParts() {
  Finder row(String said) => find
      .ancestor(of: find.text(said), matching: find.byType(Container))
      .first;
  return {
    'section': find
        .ancestor(of: find.text('알림과 보안'), matching: find.byType(Padding))
        .first,
    'row': row('알림'),
    'name': find.text('알림'),
    'note': find.text('새 메시지가 오면 알려 줍니다'),
    'switch': _within(row('알림'), find.byType(AnimatedContainer)),
    'lock row': row('앱 잠금'),
  };
}

Map<String, Finder> _noticeBlockedParts() {
  final row = find
      .ancestor(
        of: find.text('휴대폰 설정에서 꺼져 있습니다'),
        matching: find.byType(Container),
      )
      .first;
  return {
    'row': row,
    'name': find.text('알림'),
    'note': find.text('휴대폰 설정에서 꺼져 있습니다'),
    'open': _within(row, find.byType(InkWell)),
  };
}

Map<String, Finder> _devicesParts() {
  final list = find.byType(DeviceList);
  Finder line(LineIcon icon) =>
      _within(list, find.byWidgetPredicate((w) => w is Line && w.icon == icon));
  Finder row(String said) => find
      .ancestor(of: find.text(said), matching: find.byType(Container))
      .first;
  return {
    'section': find
        .ancestor(of: find.text('기기'), matching: find.byType(Padding))
        .first,
    'this phone': row('이 휴대폰'),
    'pc row': row('봇이 있는 PC, 연결됨'),
    'icon': line(LineIcon.computer),
    'name': find.text('샘의 PC'),
    'says': find.text('봇이 있는 PC, 연결됨'),
    'remove': _within(list, find.byType(InkWell)),
    'add row': row('기기 더하기'),
    'plus': line(LineIcon.plus),
    'chevron': line(LineIcon.chevronForward),
    'security': find
        .ancestor(of: find.text('보안'), matching: find.byType(Padding))
        .first,
  };
}

Map<String, Finder> _removedParts() {
  final title = find.text('샘의 PC가 아직 확인하지 않았습니다');
  return {
    'warning': find
        .ancestor(of: title, matching: find.byType(DecoratedBox))
        .first,
    'warning title': title,
    'warning text': find.textContaining('바로 차단하려면'),
    'add row': find
        .ancestor(of: find.text('기기 더하기'), matching: find.byType(Container))
        .first,
  };
}

Map<String, Finder> _sheetParts() {
  final sheet = find.byType(BottomSheet);
  final icon = _within(sheet, find.byType(Line));
  return {
    'grab': _within(sheet, find.byType(DecoratedBox)),
    'tile': find.ancestor(of: icon, matching: find.byType(DecoratedBox)).first,
    'title': find.text('샘의 노트북을 뺄까요?'),
    'line': find.textContaining('더는 대화를'),
    'cancel': _wideButton('취소'),
    'remove': find
        .ancestor(of: find.text('빼기').last, matching: find.byType(Ink))
        .first,
  };
}

Map<String, Finder> _addConfirmParts() {
  final screen = find.byType(AddConfirmScreen);
  final icon = _within(screen, find.byType(Line).last);
  return {
    'back': _within(screen, find.byType(BackArrow)),
    'tile': find.ancestor(of: icon, matching: find.byType(DecoratedBox)).first,
    'icon': icon,
    'title': find.textContaining('허용할까요?'),
    'role': find.text('대화만 하는 PC'),
    'gives': find.textContaining('대화를 모두 읽고'),
    'unasked': find.textContaining('직접 시작한'),
    'cancel': _wideButton('취소'),
    'allow': _wideButton('허용'),
  };
}

Map<String, Finder> _addDoneParts() {
  final screen = find.byType(AddDoneScreen);
  final icon = _within(screen, find.byType(Line));
  return {
    'tile': find.ancestor(of: icon, matching: find.byType(DecoratedBox)).first,
    'icon': icon,
    'title': find.textContaining('허용했습니다'),
    'then': find.text('새 PC에서도 연결을 눌러 주세요.'),
    'ok': _wideButton('확인'),
  };
}

Map<String, Finder> _addKindParts() {
  final sheet = find.byType(BottomSheet);
  Finder row(String said) =>
      find.ancestor(of: find.text(said), matching: find.byType(InkWell)).first;
  return {
    'grab': _within(sheet, find.byType(DecoratedBox)),
    'title': find.text('무엇을 더할까요?'),
    'phone row': row('휴대폰'),
    'pc row': row('PC'),
    'pc icon': _within(row('PC'), find.byType(Line)),
    'pc name': find.text('PC'),
    'pc when': find.text('새 PC에서 garam 앱을 쓸 때'),
  };
}

String _n(double? value) =>
    value == null ? '–' : value.toStringAsFixed(1).replaceAll('.0', '');

void main() {
  setUpAll(() async {
    _out.createSync(recursive: true);
    await (FontLoader(
      fontFamily,
    )..addFont(rootBundle.load('assets/fonts/PretendardVariable.ttf'))).load();
  });

  testWidgets('held lines, organizations and seats', (tester) async {
    for (final phone in [_iphone, _android]) {
      debugDefaultTargetPlatformOverride = phone.platform;
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          Future<void> save(String name) async {
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$name-${theme.name}$size');
          }

          await _showHeld(tester, phone, theme: theme, textScale: scale);
          await save('held-line');
          await _showOrgs(tester, phone, theme: theme, textScale: scale);
          await save('org-chip');
          await _showOrgs(
            tester,
            phone,
            theme: theme,
            textScale: scale,
            picking: true,
          );
          await save('org-picker');
          await _showSeat(tester, phone, theme: theme, textScale: scale);
          await save('seat');
          await _showSeat(
            tester,
            phone,
            theme: theme,
            textScale: scale,
            older: true,
          );
          await save('seat-older');
        }
      }
    }
    debugDefaultTargetPlatformOverride = null;
    tester.view.reset();
  });

  testWidgets('notification screens', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    for (final theme in [ThemeMode.light, ThemeMode.dark]) {
      for (final (size, scale) in [('', 1.0), ('-largest', _android.largest)]) {
        await _showNotifyAsk(tester, _android, theme: theme, textScale: scale);
        expect(tester.takeException(), isNull);
        await _save(tester, 'android-notify-ask-${theme.name}$size');
        for (final state in Notices.values) {
          await _showDevices(
            tester,
            _android,
            'settings',
            theme: theme,
            textScale: scale,
            notices: FakeNotices(state: state),
          );
          expect(tester.takeException(), isNull);
          await _save(
            tester,
            'android-settings-notify-${state.name}-${theme.name}$size',
          );
        }
      }
    }
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    for (final theme in [ThemeMode.light, ThemeMode.dark]) {
      for (final (size, scale) in [('', 1.0), ('-largest', _iphone.largest)]) {
        for (final state in Notices.values) {
          await _showDevices(
            tester,
            _iphone,
            'settings',
            theme: theme,
            textScale: scale,
            notices: FakeNotices(state: state),
          );
          expect(tester.takeException(), isNull);
          await _save(
            tester,
            'ios-settings-notify-${state.name}-${theme.name}$size',
          );
        }
      }
    }
    debugDefaultTargetPlatformOverride = null;
  });

  for (final phone in [_iphone, _android]) {
    testWidgets('task screens: ${phone.name}', (tester) async {
      debugDefaultTargetPlatformOverride = phone.platform;
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final MapEntry(key: name, value: title) in _drawnTasks.entries) {
            await _showTask(
              tester,
              phone,
              title,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$name-${theme.name}$size');
          }
          await _showTask(
            tester,
            phone,
            _drawnTasks['task-turn']!,
            theme: theme,
            textScale: scale,
          );
          await tester.tap(find.text('내 차례'));
          await tester.pumpAndSettle();
          await _save(tester, '${phone.name}-task-steps-${theme.name}$size');
        }
        // The whole of the longest of them.
        await _showTask(
          tester,
          phone,
          _drawnTasks['task-asks']!,
          size: Size(phone.size.width, 1200),
          theme: theme,
        );
        await _save(tester, '${phone.name}-task-asks-whole-${theme.name}');
      }
      debugDefaultTargetPlatformOverride = null;
    });
  }

  for (final phone in [_iphone, _android]) {
    testWidgets('screens: ${phone.name}', (tester) async {
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform_views,
        (_) async => null,
      );
      debugDefaultTargetPlatformOverride = phone.platform;
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        await _show(tester, phone, theme: theme);
        await _save(tester, '${phone.name}-chat-${theme.name}');
        await _show(tester, phone, theme: theme, textScale: phone.largest);
        expect(tester.takeException(), isNull);
        await _save(tester, '${phone.name}-chat-${theme.name}-largest');
        for (final tab in [AppTab.home, AppTab.cowork]) {
          await _show(
            tester,
            phone,
            theme: theme,
            tab: tab,
            host: const UnlinkedHost(),
          );
          await _save(tester, '${phone.name}-${tab.name}-${theme.name}-nopc');
        }
        for (final tab in [AppTab.home, AppTab.chat]) {
          await _show(
            tester,
            phone,
            theme: theme,
            tab: tab,
            host: const UnlinkedHost(),
            link: FakeLink(),
          );
          await tester.pumpAndSettle();
          await _save(tester, '${phone.name}-${tab.name}-${theme.name}-link');
        }
      }
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (state, host) in [
          ('home', () => FakeHost()),
          ('home-off', () => FakeHost(pcOn: false, home: demoOffHome)),
        ]) {
          for (final (size, scale) in [
            ('', 1.0),
            ('-largest', phone.largest),
          ]) {
            await _show(
              tester,
              phone,
              theme: theme,
              textScale: scale,
              tab: AppTab.home,
              host: host(),
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
        }
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          await _showNews(tester, phone, theme: theme, textScale: scale);
          expect(tester.takeException(), isNull);
          await _save(tester, '${phone.name}-home-news-${theme.name}$size');
        }
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          await _showComment(tester, phone, theme: theme, textScale: scale);
          expect(tester.takeException(), isNull);
          await _save(tester, '${phone.name}-comment-${theme.name}$size');
        }
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final (state, side, page) in [
            ('cowork', null, false),
            ('cowork-pages', '페이지', false),
            ('cowork-files', '파일', false),
            ('cowork-page', null, true),
          ]) {
            await _showCowork(
              tester,
              phone,
              side: side,
              page: page,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
        }
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          await _showTasks(tester, phone, theme: theme, textScale: scale);
          expect(tester.takeException(), isNull);
          await _save(tester, '${phone.name}-tasks-${theme.name}$size');
          await _showNewTask(tester, phone, theme: theme, textScale: scale);
          await _save(tester, '${phone.name}-task-new-${theme.name}$size');
          for (final answered in [false, true]) {
            await tester.pumpWidget(const SizedBox.shrink());
            await _showQuestion(
              tester,
              phone,
              theme: theme,
              textScale: scale,
              answered: answered,
            );
            final state = answered ? 'answered' : 'question';
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
        }
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          await _show(
            tester,
            phone,
            tab: AppTab.home,
            session: FakeSession()
              ..changes = [
                SignInChange(
                  id: 'one',
                  kind: 'apple',
                  added: true,
                  at: DateTime(2026, 12, 20),
                ),
              ],
            theme: theme,
            textScale: scale,
          );
          expect(tester.takeException(), isNull);
          await _save(tester, '${phone.name}-way-changed-${theme.name}$size');
        }
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          await _showSend(tester, phone, theme: theme, textScale: scale);
          expect(tester.takeException(), isNull);
          await _save(tester, '${phone.name}-send-${theme.name}$size');
        }
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          await _showSettings(tester, phone, theme: theme, textScale: scale);
          expect(tester.takeException(), isNull);
          await _save(tester, '${phone.name}-settings-${theme.name}$size');
          for (final (at, name) in [
            (0, 'settings-end'),
            (1, 'licences'),
            (2, 'licence'),
          ]) {
            await _showAbout(tester, phone, at, theme: theme, textScale: scale);
            await _save(tester, '${phone.name}-$name-${theme.name}$size');
          }
          for (final (state, lock) in [
            ('locked', FakeLock(passes: false)),
            ('no-screen-lock', FakeLock(screenLock: false)),
          ]) {
            await _show(
              tester,
              phone,
              theme: theme,
              textScale: scale,
              lock: lock,
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
        }
      }
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final (state, show) in [
            ('start', _showStart),
            ('offline', _showOffline),
            ('age', _showAge),
          ]) {
            await show(tester, phone, theme: theme, textScale: scale);
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
          await _showPassword(tester, phone, theme: theme, textScale: scale);
          expect(tester.takeException(), isNull);
          await _save(tester, '${phone.name}-password-${theme.name}$size');
          for (final (at, name) in [
            (0, 'forgot'),
            (1, 'forgot-code'),
            (2, 'reset-elsewhere'),
            (3, 'forgot-absent'),
          ]) {
            await _showForgot(
              tester,
              phone,
              at,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$name-${theme.name}$size');
          }
          for (final (state, email, refused) in [
            ('register', true, false),
            ('register-username', false, false),
            ('register-refused', true, true),
          ]) {
            await _showRegister(
              tester,
              phone,
              theme: theme,
              textScale: scale,
              email: email,
              refused: refused,
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
          for (final (state, way) in [
            ('elsewhere', SignInWith.google),
            ('elsewhere-apple', SignInWith.apple),
          ]) {
            await _showCode(
              tester,
              phone,
              theme: theme,
              textScale: scale,
              refusal: SignInRefusal.elsewhere,
              accounts: {way},
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
          for (final (state, refusal) in [
            ('register-code', null),
            ('register-code-wrong', SignInRefusal.codeRejected),
            ('register-exists', SignInRefusal.accountExists),
          ]) {
            await _showCode(
              tester,
              phone,
              theme: theme,
              textScale: scale,
              refusal: refusal,
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
        }
      }
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final state in _deviceStates) {
            await _showDevices(
              tester,
              phone,
              state,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull);
            await _save(
              tester,
              '${phone.name}-device-$state-${theme.name}$size',
            );
          }
          const steps = ['start', 'scan', 'confirm', 'done'];
          for (var step = 0; step < steps.length; step++) {
            await _showLink(
              tester,
              phone,
              step,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull);
            await _save(
              tester,
              '${phone.name}-link-${steps[step]}-${theme.name}$size',
            );
          }
          for (final done in [false, true]) {
            await _showStartOver(
              tester,
              phone,
              done: done,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull);
            final state = done ? 'done' : 'ask';
            await _save(
              tester,
              '${phone.name}-start-over-$state-${theme.name}$size',
            );
          }
          for (final (state, error) in <(String, Exception?)>[
            ('busy', null),
            ('unknown', ListUnknown()),
            ('failed', const FormatException('not begun')),
            ('moved', ListMoved()),
            ('no-lock', const KeyRefused(KeyRefusal.noLock)),
          ]) {
            await _showStartOverCame(
              tester,
              phone,
              error: error,
              theme: theme,
              textScale: scale,
            );
            // Only what failed unforeseen is reported.
            expect(
              tester.takeException(),
              state == 'failed' ? isFormatException : isNull,
            );
            await _save(
              tester,
              '${phone.name}-start-over-$state-${theme.name}$size',
            );
          }
          // A new list not heard of, by a phone that lost its approval
          // key, which the screen under the question says.
          await _showLink(
            tester,
            phone,
            0,
            theme: theme,
            textScale: scale,
            link: FakeLink()
              ..unknown = true
              ..mayGiveUp = true
              ..lostApproval = true,
          );
          expect(tester.takeException(), isNull);
          await _save(
            tester,
            '${phone.name}-link-start-waiting-${theme.name}$size',
          );
          await _showLink(
            tester,
            phone,
            2,
            theme: theme,
            textScale: scale,
            onPhone: true,
          );
          expect(tester.takeException(), isNull);
          await _save(
            tester,
            '${phone.name}-link-confirm-phone-${theme.name}$size',
          );
        }
      }
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        await _showChat(tester, phone, theme: theme);
        await _save(tester, '${phone.name}-talk-${theme.name}');
        await _showChat(tester, phone, theme: theme, textScale: phone.largest);
        expect(tester.takeException(), isNull);
        await _save(tester, '${phone.name}-talk-${theme.name}-largest');
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          await _show(
            tester,
            phone,
            theme: theme,
            textScale: scale,
            host: FakeHost(),
          );
          // The running mark never stops, so nothing here settles.
          for (final finder in [
            find.byType(ChatRow).first,
            find.text('작업 4개'),
            find.text('결제 기록 읽기'),
          ]) {
            // Larger text leaves the work's line above what is built.
            if (finder.evaluate().isEmpty) {
              await tester.dragUntilVisible(
                finder,
                find
                    .descendant(
                      of: find.byType(Conversation),
                      matching: find.byType(Scrollable),
                    )
                    .first,
                const Offset(0, 120),
              );
            }
            await tester.ensureVisible(finder);
            await tester.pump();
            await tester.tap(finder);
            await tester.pump();
            await tester.pump(const Duration(seconds: 1));
          }
          expect(tester.takeException(), isNull);
          await _loadImages(tester);
          await _save(tester, '${phone.name}-steps-${theme.name}$size');
          await tester.pumpWidget(const SizedBox());
        }
        await _showKept(tester, phone, theme: theme);
        await _save(tester, '${phone.name}-kept-${theme.name}');
        await _showKept(tester, phone, theme: theme, textScale: phone.largest);
        expect(tester.takeException(), isNull);
        await _save(tester, '${phone.name}-kept-${theme.name}-largest');
      }
      debugDefaultTargetPlatformOverride = null;
      tester.view.reset();
      tester.platformDispatcher.clearAllTestValues();
    });
  }

  for (final phone in [_iphone, _android]) {
    testWidgets('my PCs screens: ${phone.name}', (tester) async {
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          final link = FakeLink()
            ..myPcs = const [
              MyPc(name: '작업실 PC', on: true, device: 'one'),
              MyPc(name: '노트북', on: false, device: 'two'),
            ]
            ..waits = Completer<void>();
          Future<void> shot(String name) =>
              _save(tester, '${phone.name}-pcs-$name-${theme.name}$size');
          await _show(
            tester,
            phone,
            theme: theme,
            textScale: scale,
            host: const UnlinkedHost(),
            link: link,
          );
          await tester.pumpAndSettle();
          await shot('home');
          link.answer = AskAnswer.off;
          await _press(tester, find.text('연결').first);
          await shot('off');
          link.answer = AskAnswer.opened;
          await _press(tester, find.text('연결').first);
          await shot('scan');
          link.see!('code');
          for (var frame = 0; frame < 10; frame++) {
            await tester.pump(const Duration(milliseconds: 100));
          }
          await shot('waiting');
          link.waits!.complete();
          await tester.pumpAndSettle();
        }
      }
    });

    testWidgets('deletion screens: ${phone.name}', (tester) async {
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform_views,
        (_) async => null,
      );
      debugDefaultTargetPlatformOverride = phone.platform;
      const sole = AccountDeletion(
        nickname: '샘',
        offered: true,
        handOver: [_miru],
      );
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final (state, show) in [
            (
              'delete-login',
              () => _showDeletion(
                tester,
                phone,
                signedIn: false,
                theme: theme,
                textScale: scale,
              ),
            ),
            (
              'delete-confirm',
              () => _showDeletion(
                tester,
                phone,
                signedIn: true,
                theme: theme,
                textScale: scale,
              ),
            ),
            (
              'delete-org',
              () => _showDeletion(
                tester,
                phone,
                signedIn: true,
                account: sole,
                theme: theme,
                textScale: scale,
              ),
            ),
            (
              'closing',
              () => _showClosing(tester, phone, theme: theme, textScale: scale),
            ),
            (
              'closing-held',
              () => _showClosing(
                tester,
                phone,
                held: true,
                theme: theme,
                textScale: scale,
              ),
            ),
          ]) {
            await show();
            expect(tester.takeException(), isNull, reason: '$state $size');
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
        }
      }
      debugDefaultTargetPlatformOverride = null;
    });
  }

  for (final phone in [_iphone, _android]) {
    testWidgets('another list: ${phone.name}', (tester) async {
      debugDefaultTargetPlatformOverride = phone.platform;
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final state in ['chats', 'chat', 'settings']) {
            await _showDiffer(
              tester,
              phone,
              state,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull, reason: '$state $size');
            await _save(
              tester,
              '${phone.name}-differ-$state-${theme.name}$size',
            );
          }
        }
      }
      debugDefaultTargetPlatformOverride = null;
      tester.view.reset();
      tester.platformDispatcher.clearAllTestValues();
    });
  }

  for (final phone in [_iphone, _android]) {
    testWidgets('signed-in devices: ${phone.name}', (tester) async {
      debugDefaultTargetPlatformOverride = phone.platform;
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final state in ['', 'ask', 'done', 'kept', 'all', 'failed']) {
            await _showSessions(
              tester,
              phone,
              state: state,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull, reason: '$state $size');
            final named = state.isEmpty ? 'sessions' : 'sessions-$state';
            await _save(tester, '${phone.name}-$named-${theme.name}$size');
          }
        }
      }
      debugDefaultTargetPlatformOverride = null;
      tester.view.reset();
      tester.platformDispatcher.clearAllTestValues();
    });
  }

  for (final phone in [_iphone, _android]) {
    testWidgets('ways screens: ${phone.name}', (tester) async {
      debugDefaultTargetPlatformOverride = phone.platform;
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final (state, remove, one) in [
            ('ways', false, false),
            ('ways-remove', true, false),
            ('ways-one', false, true),
          ]) {
            await _showWays(
              tester,
              phone,
              remove: remove,
              one: one,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull, reason: '$state $size');
            await _save(tester, '${phone.name}-$state-${theme.name}$size');
          }
          for (final state in [
            'ask',
            'email',
            'email-code',
            'added',
            'elsewhere',
          ]) {
            await _showConnect(
              tester,
              phone,
              state,
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull, reason: '$state $size');
            await _save(tester, '${phone.name}-ways-$state-${theme.name}$size');
          }
        }
      }
      debugDefaultTargetPlatformOverride = null;
      tester.view.reset();
      tester.platformDispatcher.clearAllTestValues();
    });
  }

  for (final phone in [_iphone, _android]) {
    testWidgets('card and mail: ${phone.name}', (tester) async {
      debugDefaultTargetPlatformOverride = phone.platform;
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          for (final (name, screen) in [
            ('card', _cardScreen),
            ('card-from', _cardFromScreen),
            ('org-mail', _mailScreen),
          ]) {
            await _showOpened(
              tester,
              phone,
              screen(),
              theme: theme,
              textScale: scale,
            );
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$name-${theme.name}$size');
          }
        }
      }
      debugDefaultTargetPlatformOverride = null;
    });
  }

  for (final phone in [_iphone, _android]) {
    testWidgets('messages: ${phone.name}', (tester) async {
      debugDefaultTargetPlatformOverride = phone.platform;
      for (final theme in [ThemeMode.light, ThemeMode.dark]) {
        for (final (size, scale) in [('', 1.0), ('-largest', phone.largest)]) {
          await _showMessages(tester, phone, theme, scale, (name) async {
            expect(tester.takeException(), isNull);
            await _save(tester, '${phone.name}-$name-${theme.name}$size');
          });
        }
      }
      debugDefaultTargetPlatformOverride = null;
      tester.view.reset();
    });
  }

  testWidgets('the screens measure as drawn', (tester) async {
    // Apple's button is the system's own view and is not drawn here.
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform_views,
      (_) async => null,
    );
    final table = <String>[];
    final wrong = <String>[];

    Future<void> measure(
      String screen,
      List<(Phone, List<drawing.Drawn>)> drawings,
      List<(String, double, int, int)> texts,
      Future<void> Function(Phone) show,
      Map<String, Finder> Function() partsOf, {
      // The part heights are read from, where the screen above it is not
      // the drawing's.
      String? from,
    }) async {
      table.addAll([
        '',
        '| $screen | part | drawing x y w h | app x y w h | off |',
        '|---|---|---|---|---|',
      ]);
      for (final (phone, drawn) in drawings) {
        debugDefaultTargetPlatformOverride = phone.platform;
        await show(phone);
        final parts = partsOf();
        final drawnTop = from == null
            ? 0.0
            : drawn.firstWhere((row) => row.$1 == from).$3!;
        final appTop = from == null ? 0.0 : tester.getRect(parts[from]!).top;
        for (final (part, x, absoluteY, w, h) in drawn) {
          final y = absoluteY == null ? null : absoluteY - drawnTop;
          var found = false;
          try {
            found = parts[part]!.evaluate().isNotEmpty;
          } on StateError {
            found = false;
          }
          if (!found) {
            debugPrint('MISSING $screen ${phone.name} $part');
            continue;
          }
          final rect = tester.getRect(parts[part]!).translate(0, -appTop);
          final expected = [x, y, w, h];
          final actual = [rect.left, rect.top, rect.width, rect.height];
          var off = 0.0;
          for (var i = 0; i < 4; i++) {
            final difference = expected[i] == null
                ? 0.0
                : (actual[i] - expected[i]!).abs();
            if (difference > off) off = difference;
          }
          table.add(
            '| ${phone.name} | $part | ${expected.map(_n).join(' ')} | '
            '${actual.map(_n).join(' ')} | ${_n(off)} |',
          );
          if (off > 2) {
            wrong.add('$screen ${phone.name} $part is off by ${_n(off)}px');
          }
        }
      }

      table.addAll([
        '',
        '| $screen text | drawing size weight colour | app |',
        '|---|---|---|',
      ]);
      final parts = partsOf();
      for (final (part, size, weight, colour) in texts) {
        final style = tester
            .renderObject<RenderParagraph>(
              find.descendant(
                of: parts[part]!,
                matching: find.byType(RichText),
                matchRoot: true,
              ),
            )
            .text
            .style!;
        final drawn = '$size $weight ${colour.toRadixString(16)}';
        final app =
            '${style.fontSize} '
            '${style.fontVariations!.single.value.round()} '
            '${style.color!.toARGB32().toRadixString(16)}';
        table.add('| $part | $drawn | $app |');
        if (drawn != app) wrong.add('$screen $part is $app, drawn $drawn');
      }
    }

    const framed = Size(500, 900);
    const tall = Size(390, 850);
    await measure(
      'held line',
      [(_iphone, drawing.lineSheetIos)],
      const [
        ('tomorrow words', 17, 400, 0xff17181b),
        ('head title', 16.5, 600, 0xff17181b),
      ],
      (phone) => _showHeld(tester, phone, size: tall),
      _lineSheetParts,
      from: 'head face',
    );
    await measure(
      'organization chip',
      [(_iphone, drawing.orgChipIos)],
      const [('chip name', 14.5, 550, 0xff17181b)],
      (phone) => _showOrgs(tester, phone, size: tall),
      _orgChipParts,
    );
    await measure(
      'organization sheet',
      [(_iphone, drawing.orgSheetIos)],
      const [('all words', 17, 400, 0xff17181b)],
      (phone) => _showOrgs(tester, phone, size: tall, picking: true),
      _orgSheetParts,
    );
    await measure(
      'new task',
      [(_iphone, drawing.newTaskIos)],
      drawing.newTaskTexts,
      (phone) => _showNewTask(tester, phone),
      _newTaskParts,
    );
    await measure(
      'assignee sheet',
      [(_iphone, drawing.assigneeSheetIos)],
      const [],
      (phone) async {
        await _showNewTask(tester, phone);
        await tester.tap(find.text('로아').last);
        await tester.pumpAndSettle();
        await _loadImages(tester);
      },
      _assigneeSheetParts,
    );
    await measure('due sheet', [(_iphone, drawing.dueSheetIos)], const [], (
      phone,
    ) async {
      await _showNewTask(tester, phone);
      await tester.tap(find.text('1월 4일'));
      await tester.pumpAndSettle();
    }, _dueSheetParts);
    await measure(
      'task list',
      [(_iphone, drawing.tasksIos)],
      drawing.taskTexts,
      (phone) => _showTasks(tester, phone, size: framed),
      _taskParts,
    );
    await measure(
      'task question',
      [(_iphone, drawing.questionIos)],
      drawing.questionTexts,
      (phone) => _showQuestion(tester, phone, size: framed),
      _questionParts,
    );
    await measure(
      'bot card',
      [(_iphone, drawing.cardIos)],
      drawing.cardTexts,
      (phone) => _showOpened(tester, phone, _cardScreen()),
      () => _openedParts(CardScreen),
    );
    await measure(
      'organization mail',
      [(_iphone, drawing.orgMailIos)],
      drawing.orgMailTexts,
      (phone) => _showOpened(tester, phone, _mailScreen()),
      () => _openedParts(MailScreen),
    );
    await measure(
      'task question answered',
      [(_iphone, drawing.answeredIos)],
      drawing.answeredTexts,
      (phone) => _showQuestion(tester, phone, size: framed, answered: true),
      _answeredParts,
    );
    await measure(
      'chat list',
      [(_iphone, drawing.ios), (_android, drawing.android)],
      drawing.texts,
      (phone) => _show(tester, phone, size: framed),
      _parts,
    );
    await measure(
      'chat',
      [(_iphone, drawing.chatIos), (_android, drawing.chatAndroid)],
      drawing.chatTexts,
      (phone) => _showChat(tester, phone, size: framed),
      _chatParts,
    );
    await measure(
      'chat kept',
      [(_iphone, drawing.keptIos), (_android, drawing.keptAndroid)],
      drawing.keptTexts,
      (phone) => _showKept(tester, phone, size: framed),
      _keptParts,
    );
    await measure(
      'home',
      [(_iphone, drawing.homeIos), (_android, drawing.homeAndroid)],
      drawing.homeTexts,
      (phone) => _show(tester, phone, size: framed, tab: AppTab.home),
      _homeParts,
    );
    await measure(
      'home news',
      [(_iphone, drawing.homeNewsIos)],
      drawing.homeNewsTexts,
      (phone) => _showNews(tester, phone, size: framed),
      _newsParts,
      from: 'row',
    );
    await measure(
      'comment',
      [(_iphone, drawing.commentIos)],
      drawing.commentTexts,
      (phone) => _showComment(tester, phone, size: framed),
      _commentParts,
    );
    await measure(
      'task',
      [(_iphone, drawing.openTaskIos)],
      drawing.openTaskTexts,
      (phone) => _showTask(
        tester,
        phone,
        _drawnTasks['task-asks']!,
        size: const Size(500, 1300),
      ),
      _openTaskParts,
    );
    await measure(
      'cowork recent',
      [
        (_iphone, drawing.coworkRecentIos),
        (_android, drawing.coworkRecentAndroid),
      ],
      drawing.coworkRecentTexts,
      (phone) => _showCowork(tester, phone, size: framed),
      _coworkParts,
    );
    await measure(
      'cowork pages',
      [
        (_iphone, drawing.coworkPagesIos),
        (_android, drawing.coworkPagesAndroid),
      ],
      drawing.coworkPagesTexts,
      (phone) => _showCowork(tester, phone, side: '페이지', size: framed),
      _treeParts,
    );
    await measure(
      'cowork files',
      [
        (_iphone, drawing.coworkFilesIos),
        (_android, drawing.coworkFilesAndroid),
      ],
      drawing.coworkFilesTexts,
      (phone) => _showCowork(tester, phone, side: '파일', size: framed),
      _coworkParts,
    );
    await measure(
      'cowork page',
      [(_iphone, drawing.coworkPageIos), (_android, drawing.coworkPageAndroid)],
      drawing.coworkPageTexts,
      (phone) => _showCowork(tester, phone, page: true, size: framed),
      _pageParts,
    );
    await measure(
      'password',
      [(_iphone, drawing.passwordIos), (_android, drawing.passwordAndroid)],
      drawing.passwordTexts,
      (phone) => _showPassword(tester, phone, size: framed),
      _passwordParts,
    );
    await measure(
      'start',
      [(_iphone, drawing.startIos), (_android, drawing.startAndroid)],
      drawing.startTexts,
      (phone) => _showStart(tester, phone, size: framed),
      _startParts,
    );
    await measure(
      'register',
      [(_iphone, drawing.registerIos), (_android, drawing.registerAndroid)],
      drawing.registerTexts,
      (phone) => _showRegister(tester, phone, size: framed),
      _registerParts,
    );
    await measure(
      'register username',
      [
        (_iphone, drawing.registerUsernameIos),
        (_android, drawing.registerUsernameAndroid),
      ],
      const [],
      (phone) => _showRegister(tester, phone, size: framed, email: false),
      _registerParts,
    );
    await measure(
      'register refused',
      [(_iphone, drawing.refusedIos), (_android, drawing.refusedAndroid)],
      drawing.refusedTexts,
      (phone) => _showRegister(tester, phone, size: framed, refused: true),
      _registerParts,
    );
    await measure(
      'code',
      [(_iphone, drawing.codeIos), (_android, drawing.codeAndroid)],
      drawing.codeTexts,
      (phone) => _showCode(tester, phone, size: framed),
      _codeParts,
    );
    await measure(
      'code wrong',
      [(_iphone, drawing.codeWrongIos), (_android, drawing.codeWrongAndroid)],
      const [],
      (phone) => _showCode(
        tester,
        phone,
        size: framed,
        refusal: SignInRefusal.codeRejected,
      ),
      _codeParts,
    );
    await measure(
      'exists',
      [(_iphone, drawing.existsIos), (_android, drawing.existsAndroid)],
      drawing.existsTexts,
      (phone) => _showCode(
        tester,
        phone,
        size: framed,
        refusal: SignInRefusal.accountExists,
      ),
      _codeParts,
    );
    await measure(
      'elsewhere',
      [(_iphone, drawing.elsewhereIos), (_android, drawing.elsewhereAndroid)],
      drawing.elsewhereTexts,
      (phone) => _showCode(
        tester,
        phone,
        size: framed,
        refusal: SignInRefusal.elsewhere,
        accounts: {SignInWith.google},
      ),
      _codeParts,
    );
    await measure(
      'elsewhere apple',
      [
        (_iphone, drawing.elsewhereAppleIos),
        (_android, drawing.elsewhereAppleAndroid),
      ],
      const [],
      (phone) => _showCode(
        tester,
        phone,
        size: framed,
        refusal: SignInRefusal.elsewhere,
        accounts: {SignInWith.apple},
      ),
      _codeParts,
    );
    await measure(
      'offline',
      [(_iphone, drawing.offlineIos)],
      const [],
      (phone) => _showOffline(tester, phone, size: framed),
      _offlineParts,
    );
    await measure(
      'age',
      [(_iphone, drawing.ageIos), (_android, drawing.ageAndroid)],
      drawing.ageTexts,
      (phone) => _showAge(tester, phone, size: framed),
      _ageParts,
    );
    await measure(
      'send',
      [(_iphone, drawing.sendIos), (_android, drawing.sendAndroid)],
      drawing.sendTexts,
      (phone) => _showSend(tester, phone, size: framed),
      _sendParts,
    );
    for (final (name, ios, android, show) in [
      (
        'delete login',
        drawing.deleteLoginIos,
        drawing.deleteLoginAndroid,
        (Phone phone) =>
            _showDeletion(tester, phone, signedIn: false, size: framed),
      ),
      (
        'delete confirm',
        drawing.deleteConfirmIos,
        drawing.deleteConfirmAndroid,
        (Phone phone) =>
            _showDeletion(tester, phone, signedIn: true, size: framed),
      ),
      (
        'delete org',
        drawing.deleteOrgIos,
        drawing.deleteOrgAndroid,
        (Phone phone) => _showDeletion(
          tester,
          phone,
          signedIn: true,
          size: framed,
          account: const AccountDeletion(
            nickname: '샘',
            offered: true,
            handOver: [_miru],
          ),
        ),
      ),
    ]) {
      await measure(
        name,
        [(_iphone, ios), (_android, android)],
        name == 'delete login' ? const [] : drawing.deleteTexts,
        show,
        () {
          final parts = _deletionParts();
          // The confirming button is named as the row that led here.
          if (name == 'delete confirm') {
            parts['delete'] = find.widgetWithText(WideButton, '계정 삭제');
          }
          return parts;
        },
      );
    }
    for (final held in [false, true]) {
      await measure(
        held ? 'closing held' : 'closing',
        [
          (_iphone, held ? drawing.heldIos : drawing.closingIos),
          (_android, held ? drawing.heldAndroid : drawing.closingAndroid),
        ],
        drawing.closingTexts,
        (phone) => _showClosing(tester, phone, held: held, size: framed),
        () =>
            _deletionParts()
              ..['keep'] = find.widgetWithText(WideButton, '계정 유지'),
      );
    }
    for (final (screen, at, drawings, texts, parts) in [
      (
        'forgot',
        0,
        [(_iphone, drawing.forgotIos), (_android, drawing.forgotAndroid)],
        drawing.forgotTexts,
        _forgotParts,
      ),
      (
        'reset',
        1,
        [(_iphone, drawing.resetIos), (_android, drawing.resetAndroid)],
        drawing.resetTexts,
        _resetParts,
      ),
      (
        'reset elsewhere',
        2,
        [
          (_iphone, drawing.resetElsewhereIos),
          (_android, drawing.resetElsewhereAndroid),
        ],
        <(String, double, int, int)>[],
        _resetElsewhereParts,
      ),
    ]) {
      await measure(
        screen,
        drawings,
        texts,
        (phone) => _showForgot(tester, phone, at, size: framed),
        parts,
      );
    }
    await measure(
      'forgot link',
      [(_iphone, drawing.forgotLinkIos), (_android, drawing.forgotLinkAndroid)],
      <(String, double, int, int)>[],
      (phone) async {
        await _show(
          tester,
          phone,
          size: framed,
          session: FakeSession(signedIn: false, email: true),
        );
        await tester.tap(find.text('비밀번호로 로그인'));
        await tester.pumpAndSettle();
      },
      () => {'button': find.byType(WideButton), 'link': _linkOf('비밀번호를 잊었나요?')},
    );
    await measure(
      'settings',
      [(_iphone, drawing.settingsIos), (_android, drawing.settingsAndroid)],
      drawing.settingsTexts,
      (phone) => _showSettings(tester, phone, size: framed),
      _settingsParts,
    );
    for (final (screen, at, drawings, texts, parts) in [
      (
        'about',
        0,
        [(_iphone, drawing.aboutIos), (_android, drawing.aboutAndroid)],
        drawing.aboutTexts,
        _aboutParts,
      ),
      (
        'licences',
        1,
        [(_iphone, drawing.licencesIos), (_android, drawing.licencesAndroid)],
        drawing.licencesTexts,
        _licencesParts,
      ),
      (
        'licence',
        2,
        [(_iphone, drawing.licenceIos), (_android, drawing.licenceAndroid)],
        drawing.licenceTexts,
        _licenceParts,
      ),
    ]) {
      await measure(
        screen,
        drawings,
        texts,
        (phone) => _showAbout(tester, phone, at, size: framed),
        parts,
        from: at == 0 ? 'section' : null,
      );
    }
    await measure(
      'notify ask',
      [(_android, drawing.notifyAskAndroid)],
      drawing.notifyAskTexts,
      (phone) => _showNotifyAsk(tester, phone, size: framed),
      _notifyAskParts,
    );
    for (final (screen, state, ios, android, texts, parts) in [
      (
        'notification row',
        Notices.on,
        drawing.noticeRowIos,
        drawing.noticeRowAndroid,
        drawing.noticeRowTexts,
        _noticeRowParts,
      ),
      (
        'notification blocked',
        Notices.blocked,
        drawing.noticeBlockedIos,
        drawing.noticeBlockedAndroid,
        drawing.noticeRowTexts,
        _noticeBlockedParts,
      ),
    ]) {
      await measure(
        screen,
        [(_iphone, ios), (_android, android)],
        texts,
        (phone) => _showDevices(
          tester,
          phone,
          'settings',
          size: framed,
          notices: FakeNotices(state: state),
        ),
        parts,
      );
    }
    await measure(
      'link start',
      [(_iphone, drawing.linkStartIos), (_android, drawing.linkStartAndroid)],
      drawing.linkStartTexts,
      (phone) => _showLink(tester, phone, 0, size: framed),
      _linkStartParts,
    );
    for (final (screen, drawings, texts, done, parts) in [
      (
        'start over',
        [(_iphone, drawing.startOverIos), (_android, drawing.startOverAndroid)],
        drawing.startOverTexts,
        false,
        _startOverParts,
      ),
      (
        'start over done',
        [(_iphone, drawing.startDoneIos), (_android, drawing.startDoneAndroid)],
        drawing.startDoneTexts,
        true,
        _startDoneParts,
      ),
    ]) {
      await measure(
        screen,
        drawings,
        texts,
        (phone) => _showStartOver(tester, phone, done: done, size: framed),
        parts,
      );
    }
    await measure(
      'link scan',
      [(_iphone, drawing.linkScanIos), (_android, drawing.linkScanAndroid)],
      drawing.linkScanTexts,
      (phone) => _showLink(tester, phone, 1, size: framed),
      _linkScanParts,
    );
    await measure(
      'link confirm',
      [
        (_iphone, drawing.linkConfirmIos),
        (_android, drawing.linkConfirmAndroid),
      ],
      drawing.linkConfirmTexts,
      (phone) => _showLink(tester, phone, 2, size: framed),
      _linkConfirmParts,
    );
    await measure(
      'link confirm phone',
      [(_iphone, drawing.linkPhoneIos), (_android, drawing.linkPhoneAndroid)],
      drawing.linkConfirmTexts,
      (phone) => _showLink(tester, phone, 2, size: framed, onPhone: true),
      _linkPhoneParts,
    );
    await measure(
      'link done',
      [(_iphone, drawing.linkDoneIos), (_android, drawing.linkDoneAndroid)],
      drawing.linkDoneTexts,
      (phone) => _showLink(tester, phone, 3, size: framed),
      _linkDoneParts,
    );
    for (final (screen, state, drawings, texts, parts) in [
      (
        'devices',
        'settings',
        [(_iphone, drawing.devicesIos), (_android, drawing.devicesAndroid)],
        drawing.devicesTexts,
        _devicesParts,
      ),
      (
        'removed',
        'removed',
        [(_iphone, drawing.removedIos), (_android, drawing.removedAndroid)],
        drawing.removedTexts,
        _removedParts,
      ),
      (
        'remove sheet',
        'remove',
        [(_iphone, drawing.sheetIos), (_android, drawing.sheetAndroid)],
        drawing.sheetTexts,
        _sheetParts,
      ),
      (
        'add confirm',
        'add-confirm',
        [
          (_iphone, drawing.addConfirmIos),
          (_android, drawing.addConfirmAndroid),
        ],
        drawing.addConfirmTexts,
        _addConfirmParts,
      ),
      (
        'add done',
        'add-done',
        [(_iphone, drawing.addDoneIos), (_android, drawing.addDoneAndroid)],
        drawing.addDoneTexts,
        _addDoneParts,
      ),
      (
        'add phone code',
        'add-phone-code',
        [
          (_iphone, drawing.addPhoneCodeIos),
          (_android, drawing.addPhoneCodeAndroid),
        ],
        drawing.addPhoneCodeTexts,
        _addPhoneCodeParts,
      ),
      (
        'add phone late',
        'add-phone-late',
        [
          (_iphone, drawing.addPhoneLateIos),
          (_android, drawing.addPhoneLateAndroid),
        ],
        drawing.addPhoneLateTexts,
        _addPhoneLateParts,
      ),
      (
        'add kind',
        'add-kind',
        [(_iphone, drawing.addKindIos), (_android, drawing.addKindAndroid)],
        drawing.addKindTexts,
        _addKindParts,
      ),
      (
        'add numbers link',
        'add-scan',
        [
          (_iphone, drawing.addNumLinkIos),
          (_android, drawing.addNumLinkAndroid),
        ],
        drawing.addNumLinkTexts,
        _addNumLinkParts,
      ),
      (
        'add number',
        'add-num',
        [(_iphone, drawing.addNumIos), (_android, drawing.addNumAndroid)],
        drawing.addNumTexts,
        _addNumParts,
      ),
      (
        'add number show',
        'add-num-ok',
        [
          (_iphone, drawing.addNumShowIos),
          (_android, drawing.addNumShowAndroid),
        ],
        drawing.addNumShowTexts,
        _addNumShowParts,
      ),
      (
        'add number wrong',
        'add-num-wrong',
        [
          (_iphone, drawing.addNumWrongIos),
          (_android, drawing.addNumWrongAndroid),
        ],
        drawing.addNumStopTexts,
        _addNumStopParts,
      ),
      (
        'add number late',
        'add-num-late',
        [
          (_iphone, drawing.addNumWrongIos),
          (_android, drawing.addNumWrongAndroid),
        ],
        drawing.addNumStopTexts,
        _addNumStopParts,
      ),
      (
        'add number blocked',
        'add-num-blocked',
        [
          (_iphone, drawing.addNumBlockedIos),
          (_android, drawing.addNumBlockedAndroid),
        ],
        drawing.addNumStopTexts,
        _addNumStopParts,
      ),
    ]) {
      await measure(
        screen,
        drawings,
        texts,
        (phone) => _showDevices(tester, phone, state, size: framed),
        parts,
      );
    }
    for (final (state, drawings, texts, parts) in [
      (
        '',
        [(_iphone, drawing.sessionsIos), (_android, drawing.sessionsAndroid)],
        drawing.sessionsTexts,
        _sessionsParts,
      ),
      (
        'ask',
        [
          (_iphone, drawing.sessionsAskIos),
          (_android, drawing.sessionsAskAndroid),
        ],
        drawing.waysRemoveTexts,
        _sessionsAskParts,
      ),
      (
        'done',
        [
          (_iphone, drawing.sessionsDoneIos),
          (_android, drawing.sessionsDoneAndroid),
        ],
        const <(String, double, int, int)>[],
        _sessionsDoneParts,
      ),
      (
        'failed',
        [
          (_iphone, drawing.sessionsFailedIos),
          (_android, drawing.sessionsFailedAndroid),
        ],
        drawing.waysRemoveTexts,
        _sessionsFailedParts,
      ),
    ]) {
      await measure(
        'sessions $state',
        drawings,
        texts,
        (phone) => _showSessions(tester, phone, state: state, size: framed),
        parts,
      );
    }
    for (final (state, drawings, parts) in [
      (
        'chats',
        [
          (_iphone, drawing.differChatsIos),
          (_android, drawing.differChatsAndroid),
        ],
        _differParts,
      ),
      (
        'chat',
        [
          (_iphone, drawing.differChatIos),
          (_android, drawing.differChatAndroid),
        ],
        _differParts,
      ),
      (
        'settings',
        [
          (_iphone, drawing.differSettingsIos),
          (_android, drawing.differSettingsAndroid),
        ],
        _differSettingsParts,
      ),
    ]) {
      await measure(
        'differ $state',
        drawings,
        drawing.differTexts,
        (phone) => _showDiffer(tester, phone, state, size: framed),
        parts,
      );
    }
    await measure(
      'ways',
      [(_iphone, drawing.waysIos), (_android, drawing.waysAndroid)],
      drawing.waysTexts,
      (phone) => _showWays(tester, phone, size: framed),
      _waysParts,
    );
    await measure(
      'ways remove',
      [(_iphone, drawing.waysRemoveIos), (_android, drawing.waysRemoveAndroid)],
      drawing.waysRemoveTexts,
      (phone) => _showWays(tester, phone, remove: true, size: framed),
      _waysRemoveParts,
    );
    for (final (state, drawings, texts, parts) in [
      (
        'ask',
        [
          (_iphone, drawing.connectAskIos),
          (_android, drawing.connectAskAndroid),
        ],
        drawing.connectAskTexts,
        _connectAskParts,
      ),
      (
        'email',
        [
          (_iphone, drawing.connectEmailIos),
          (_android, drawing.connectEmailAndroid),
        ],
        drawing.connectEmailTexts,
        _connectEmailParts,
      ),
      (
        'email-code',
        [
          (_iphone, drawing.connectCodeIos),
          (_android, drawing.connectCodeAndroid),
        ],
        drawing.connectCodeTexts,
        _connectCodeParts,
      ),
      (
        'elsewhere',
        [
          (_iphone, drawing.connectElsewhereIos),
          (_android, drawing.connectElsewhereAndroid),
        ],
        drawing.waysRemoveTexts,
        _connectElsewhereParts,
      ),
      (
        'added',
        [
          (_iphone, drawing.connectAddedIos),
          (_android, drawing.connectAddedAndroid),
        ],
        drawing.waysTexts,
        _connectAddedParts,
      ),
    ]) {
      await measure(
        'ways $state',
        drawings,
        texts,
        (phone) => _showConnect(tester, phone, state, size: framed),
        parts,
      );
    }
    for (final (state, drawn, parts)
        in <(String, List<drawing.Drawn>, Map<String, Finder> Function())>[
          (
            'more',
            drawing.moreIos,
            () => {
              'edit row': _pressed('제목과 내용 고치기'),
              'delete row': _pressed('삭제'),
            },
          ),
          (
            'edit',
            drawing.editIos,
            () => {
              'close': find.byTooltip('닫기'),
              'save': _pressed('저장'),
              'title': find.byType(TextField).first,
            },
          ),
          (
            'discard',
            drawing.discardIos,
            () => _sureParts('고친 내용을 버릴까요?', '저장하지 않은', '버리기'),
          ),
          (
            'mine',
            drawing.myCommentIos,
            () => {
              'face': find.descendant(
                of: find.byType(CommentRow).last,
                matching: find.byType(InitialAvatar),
              ),
              'more': find.byTooltip('댓글 더 보기'),
            },
          ),
          (
            'comment-more',
            drawing.moreIos,
            () => {'edit row': _pressed('고치기'), 'delete row': _pressed('삭제')},
          ),
          (
            'comment-edit',
            drawing.editCommentIos,
            () => {
              'dock': find.byType(ChangeDock),
              'heading': find.text('댓글 고치기'),
              'stop': find.byTooltip('고치기 그만두기'),
              'box': find
                  .ancestor(
                    of: find.descendant(
                      of: find.byType(ChangeDock),
                      matching: find.byType(TextField),
                    ),
                    matching: find.byType(DecoratedBox),
                  )
                  .first,
            },
          ),
          (
            'comment-delete',
            drawing.discardIos,
            () => _sureParts('이 댓글을 삭제할까요?', '되돌릴 수', '삭제'),
          ),
          (
            'mention',
            drawing.mentionIos,
            () => {
              'list': find.byType(MentionList),
              'first': _pressed('진'),
              'second': _pressed('이지민'),
            },
          ),
          ('asked', drawing.withdrawIos, () => {'button': _pressed('질문 거두기')}),
          (
            'withdraw',
            drawing.withdrawAskIos,
            () => _sureParts('이 질문을 거둘까요?', '더 답할 수', '거두기'),
          ),
          (
            'share',
            drawing.shareIos,
            () => {
              'title': find.text('로아에게 이 문서도 공유할까요?'),
              'first': _row('신제품 소개 글'),
              'second': _row('사양표 2027'),
              'role': find.text('편집').first,
              'no': _pressed('안 함'),
              'yes': _pressed('공유'),
            },
          ),
        ]) {
      await measure(
        'writing $state',
        [(_iphone, drawn)],
        const [],
        (phone) => _showWriting(tester, phone, state),
        parts,
        from: switch (state) {
          'mine' => 'face',
          'comment-edit' => 'dock',
          'mention' => 'list',
          _ => null,
        },
      );
    }
    for (final state in _writingStates) {
      for (final phone in [_iphone, _android]) {
        for (final theme in [ThemeMode.light, ThemeMode.dark]) {
          for (final scale in [1.0, phone.largest]) {
            debugDefaultTargetPlatformOverride = phone.platform;
            await _showWriting(
              tester,
              phone,
              state,
              theme: theme,
              textScale: scale,
            );
            await _save(
              tester,
              '${phone.name}-writing-$state-${theme.name}'
              '${scale == 1 ? '' : '-largest'}',
            );
          }
        }
      }
    }
    debugDefaultTargetPlatformOverride = null;
    tester.view.reset();
    File('${_out.path}/measure.md').writeAsStringSync('${table.join('\n')}\n');
    debugPrint(table.join('\n'));
    expect(wrong, isEmpty);
  });
}
