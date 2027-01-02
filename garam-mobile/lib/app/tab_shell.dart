import 'dart:async';
import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../auth/lock_port.dart';
import '../cards/card_screen.dart';
import '../cards/cards_port.dart';
import '../cowork/page_body.dart';
import '../inbox/mail_screen.dart';
import '../deletion/deletion_port.dart';
import '../inbox/company_screen.dart';
import '../api/gaps.dart';
import '../chat/chat_list_screen.dart';
import '../chat/chat_screen.dart';
import '../chat/org_chats_port.dart';
import '../comments/comment_screen.dart';
import '../comments/comments_port.dart';
import '../cowork/cowork_port.dart';
import '../cowork/cowork_screen.dart';
import '../cowork/link_sheet.dart';
import '../design/measures.dart';
import '../devices/devices_port.dart';
import '../devices/link_port.dart';
import '../devices/add_pc_page.dart';
import '../devices/link_start_screen.dart';
import '../home/home_screen.dart';
import '../home/line_sheet.dart';
import '../home/send_screen.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart';
import '../inbox/inbox_port.dart';
import '../inbox/inbox_sections.dart';
import '../inbox/line_actions.dart';
import '../cowork/page_screen.dart';
import '../l10n/app_localizations.dart';
import '../messages/draft.dart';
import '../messages/messages_port.dart';
import '../messages/talk_screen.dart';
import '../messages/write_screen.dart';
import '../seats/seat_rows.dart';
import '../seats/seat_screen.dart';
import '../seats/seats_port.dart';
import '../notices/notices_port.dart';
import '../notices/notify_ask_screen.dart';
import '../settings/settings_screen.dart';
import '../tasks/new_task_screen.dart';
import '../tasks/org_filter.dart';
import '../tasks/question_screen.dart';
import '../tasks/task_list_screen.dart';
import '../tasks/task_screen.dart';
import '../tasks/tasks_port.dart';
import 'bottom_menu.dart';
import '../sign_ins/change_notice.dart';
import '../sign_ins/ways_port.dart';
import '../sign_ins/ways_screen.dart';

enum AppTab { home, chat, cowork }

/// The screens of the bottom menu. Each keeps its place while
/// another is shown; back leads home, then leaves the app.
class TabShell extends StatefulWidget {
  const TabShell({
    super.key,
    required this.host,
    required this.lock,
    required this.session,
    required this.startTab,
    required this.now,
    required this.cowork,
    this.link,
    this.devices,
    this.notices,
    this.tasks,
    this.inbox,
    this.comments,
    this.cards,
    this.seats,
    this.messages,
    this.orgChats,
  });

  final HostPort host;
  final OrgChatsPort? orgChats;
  final LockPort lock;
  final WaysPort session;
  final LinkPort? link;
  final DevicesPort? devices;
  final NoticesPort? notices;
  final TasksPort? tasks;
  final InboxPort? inbox;
  final CommentsPort? comments;
  final CardsPort? cards;
  final SeatsPort? seats;
  final MessagesPort? messages;
  final AppTab startTab;
  final DateTime Function() now;

  /// Whether the menu has Cowork.
  final CoworkPort cowork;

  @override
  State<TabShell> createState() => _TabShellState();
}

class _TabShellState extends State<TabShell> {
  late AppTab _tab = widget.startTab;
  final _scrolls = {for (final tab in AppTab.values) tab: ScrollController()};
  late final Stream<ChatList> _chats = widget.host
      .watchChats()
      .asBroadcastStream();
  ChatList? _latest;
  // The port's own stream: its reads end with the last that watches,
  // as the session's shell goes.
  late final Stream<OrgChatList>? _orgChats = widget.orgChats?.watchChats();
  OrgChatList? _orgChatList;

  /// Unsent words by chat; gone with the session's shell.
  final _drafts = <String, String>{};
  late final Stream<Home> _homes = widget.host.watchHome().asBroadcastStream();
  Home? _home;
  late final Stream<TaskList>? _tasks = widget.tasks
      ?.watch()
      .asBroadcastStream();
  TaskList? _taskList;
  late final Stream<InboxList>? _inboxes = widget.inbox
      ?.watch()
      .asBroadcastStream();
  InboxList? _inboxList;

  /// The organizations one of which the home can look at alone.
  var _orgs = const <TaskOrg>[];
  TaskOrg? _org;
  StreamSubscription<InboxList>? _orgReading;
  InboxList? _orgInbox;
  var _orgUnread = false;

  /// What of the seats waits for the person, and whether their own
  /// could not be read.
  SeatWaits? _seats;
  var _seatsUnread = false;

  /// Whether this garam has messages. One that could not be told
  /// leaves what was known.
  var _canMessage = false;

  /// What is being written, kept while the app runs: the new message,
  /// and the replies by organization and whom they are to.
  final _writing = MessageDraft();
  final _replies = <(String, String), MessageDraft>{};

  /// What is said where something asked of a line did not go.
  String? _problem;
  StreamSubscription<Home>? _unlinked;
  AppLifecycleListener? _resumes;

  /// The changes of the ways still to be told of, the newest first.
  var _changes = const <SignInChange>[];

  /// Asked once in a run, so that a person who left it open is not
  /// asked again until the next.
  var _asked = false;
  var _shown = false;

  /// A phone that no PC has approved is led to linking once, and the
  /// way back leads home. The first word of the PCs decides, which
  /// comes once it is known whether there are any.
  @override
  void initState() {
    super.initState();
    final notices = widget.notices;
    notices?.addListener(_ask);
    _resumes = AppLifecycleListener(
      onResume: () {
        notices?.refresh();
        unawaited(_readChanges());
        _readAgain();
      },
    );
    unawaited(_readChanges());
    unawaited(_readOrgs());
    unawaited(_readMessages());
    final link = widget.link;
    if (link == null) return;
    _unlinked = _homes.listen((home) {
      unawaited(_unlinked?.cancel());
      _unlinked = null;
      if (home is NoHomeHost) unawaited(_lead(link));
    });
  }

  /// A phone that is in the list already has no PC to show only because
  /// none is in it, so it is led to adding one.
  Future<void> _lead(LinkPort link) async {
    final StartAsk ask;
    try {
      ask = await link.startAsk();
    } on Exception catch (error) {
      // Nothing opens by itself on no answer, or with remote use off.
      debugPrint('not looked: ${error.runtimeType}');
      return;
    }
    if (!mounted) return;
    final devices = widget.devices;
    if (!ask.listed || ask.lostApproval) {
      _openLink(link);
    } else if (devices != null) {
      _push(AddPcPage(port: devices, now: widget.now));
    }
  }

  void _openLink(LinkPort link) => _push(
    LinkStartScreen(
      link: link,
      ways: widget.session,
      devices: widget.devices,
      now: widget.now,
    ),
  );

  /// What cannot be read is told at the next look.
  Future<void> _readChanges() async {
    try {
      final changes = await widget.session.signInChanges();
      if (mounted) setState(() => _changes = changes);
    } on Exception catch (error) {
      debugPrint('changes unread: ${error.runtimeType}');
    }
  }

  /// Closing the newest shows the one before.
  Future<void> _closeChange(SignInChange change) async {
    setState(
      () => _changes = [
        for (final one in _changes)
          if (one.id != change.id) one,
      ],
    );
    try {
      await widget.session.closeSignInChange(change);
    } on Exception catch (error) {
      debugPrint('change not closed: ${error.runtimeType}');
    }
  }

  /// The ways may be changed there, which is told too.
  Future<void> _openMethods() async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(builder: (_) => WaysScreen(port: widget.session)),
    );
    await _readChanges();
  }

  /// Screens over this one, such as linking, are left first.
  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _shown = ModalRoute.of(context)?.isCurrent ?? true;
    _ask();
  }

  void _ask() {
    final notices = widget.notices;
    if (notices == null || _asked || !_shown || !notices.due) return;
    _asked = true;
    // Not while the screen is being built.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      if (notices.prompts) {
        unawaited(notices.turn(true));
      } else {
        _push(NotifyAskScreen(notices: notices));
      }
    });
    WidgetsBinding.instance.ensureVisualUpdate();
  }

  @override
  void dispose() {
    widget.notices?.removeListener(_ask);
    _resumes?.dispose();
    unawaited(_unlinked?.cancel());
    unawaited(_orgReading?.cancel());
    _writing.dispose();
    for (final draft in _replies.values) {
      draft.dispose();
    }
    for (final scroll in _scrolls.values) {
      scroll.dispose();
    }
    super.dispose();
  }

  /// What garam holds may have changed meanwhile.
  void _readAgain() {
    unawaited(widget.tasks?.refresh());
    unawaited(widget.inbox?.refresh());
    unawaited(widget.orgChats?.refresh());
    unawaited(_readOrgs());
    unawaited(_readMessages());
  }

  Future<void> _readMessages() async {
    final reachable = await widget.messages?.reachable();
    if (reachable != null && mounted) {
      setState(() => _canMessage = reachable);
    }
  }

  Widget _talkScreen(
    MessagesPort messages,
    String org,
    String orgName,
    String other,
  ) => TalkScreen(
    messages: messages,
    org: org,
    orgName: orgName,
    other: other,
    draft: _replies.putIfAbsent((org, other), MessageDraft.new),
    now: widget.now,
  );

  void _write(MessagesPort messages) => _push(
    WriteScreen(
      messages: messages,
      draft: _writing,
      onSent: (context, to) => unawaited(
        Navigator.of(context).pushReplacement(
          MaterialPageRoute<void>(
            builder: (_) => _talkScreen(messages, to.org, to.orgName, to.id),
          ),
        ),
      ),
    ),
  );

  /// Organizations that cannot be read leave those already known.
  Future<void> _readOrgs() async {
    final tasks = widget.tasks;
    if (tasks == null || widget.inbox == null) return;
    final List<TaskOrg> orgs;
    try {
      orgs = await tasks.orgs();
    } on Exception catch (error) {
      debugPrint('organizations unread: ${error.runtimeType}');
      // Their own seats need no list of organizations.
      await _readSeats(_orgs);
      return;
    }
    if (!mounted) return;
    setState(() => _orgs = orgs);
    if (_org != null && !orgs.any((org) => org.slug == _org!.slug)) {
      _look(null);
    }
    await _readSeats(orgs);
  }

  /// A read that fails keeps what was read before.
  Future<void> _readSeats(List<TaskOrg> orgs) async {
    final seats = widget.seats;
    if (seats == null) return;
    try {
      final read = await seats.waiting({
        for (final org in orgs) org.slug: org.name,
      });
      if (!mounted) return;
      setState(() {
        _seats = keepUnread(_seats, read);
        _seatsUnread = false;
      });
    } on SeatsUnread {
      if (mounted) setState(() => _seatsUnread = true);
    }
  }

  List<SeatWait> get _waits => _seats?.list ?? const [];

  /// Looks at [org] alone, or at all of them where null.
  void _look(TaskOrg? org) {
    unawaited(_orgReading?.cancel());
    setState(() {
      _org = org;
      _orgInbox = null;
      _orgUnread = false;
      _problem = null;
    });
    _orgReading = org == null
        ? null
        : widget.inbox
              ?.watch(org: org.slug)
              .listen(
                (list) => setState(() {
                  _orgInbox = list;
                  _orgUnread = false;
                }),
                onError: (Object _) => setState(() => _orgUnread = true),
              );
  }

  /// How many wait in [org], or anywhere where null.
  Future<int?> _turns(TaskOrg? org, Home? home) async {
    final mine = [
      for (final task in _taskList?.open ?? const <TaskSummary>[])
        if (task.inTurn) task,
    ];
    if (org == null) {
      return homeCount(home, withSeats(_inboxList, _waits), mine);
    }
    try {
      final inbox = await widget.inbox?.watch(org: org.slug).first;
      return turnCount(0, withSeats(inbox, _waits, org: org.slug), [
        for (final task in mine)
          if (task.org == org.slug) task,
      ]);
    } on Exception catch (error) {
      debugPrint('count unread: ${error.runtimeType}');
      return null;
    }
  }

  Future<void> _chooseOrg(Home? home) async {
    final pick = await chooseOrgFilter(
      context,
      _orgs,
      _org,
      (org) => _turns(org, home),
    );
    if (pick != null && mounted) _look(pick.org);
  }

  Future<void> _hold(InboxLine line, List<LineAction> actions) async {
    final action = await chooseLineAction(
      context,
      line,
      actions,
      now: widget.now,
    );
    if (action != null && mounted) await _act(line, action);
  }

  Future<void> _act(InboxLine line, LineAction action) async {
    final inbox = widget.inbox;
    if (inbox == null) return;
    final words = Words.of(context);
    final ids = [for (final row in line.rows) row.id];
    setState(() => _problem = null);
    try {
      await switch (action) {
        LineAction.tomorrow => inbox.putOff(ids, tomorrowMorning(widget.now())),
        LineAction.nextWeek => inbox.putOff(ids, nextMonday(widget.now())),
        LineAction.now => inbox.putOff(ids, null),
        LineAction.done => inbox.finish(ids),
        LineAction.unread => inbox.markUnread(ids),
      };
    } on InboxUnchanged catch (unchanged) {
      if (!mounted) return;
      setState(
        () => _problem = unchanged.moving
            ? words.tasksMovingRetry
            : words.openFailed,
      );
    }
  }

  /// Choosing the shown tab again goes back to its top.
  void _choose(AppTab tab) {
    if (tab == AppTab.home) {
      _problem = null;
      _readAgain();
    } else if (tab == AppTab.chat) {
      unawaited(widget.orgChats?.refresh());
    }
    if (tab != _tab) {
      HapticFeedback.selectionClick();
      setState(() => _tab = tab);
      return;
    }
    final scroll = _scrolls[tab]!;
    if (scroll.hasClients) {
      scroll.animateTo(
        0,
        duration: const Duration(milliseconds: 250),
        curve: Curves.easeOut,
      );
    }
  }

  void _open(String chatId) => _push(
    ChatScreen(
      host: widget.host,
      chatId: chatId,
      drafts: _drafts,
      now: widget.now,
      onOpenSend: _openSend,
      onHome: _toHome,
      onRelink: _relink,
    ),
  );

  void _openOrganization(OrgChatsPort port, String chatId) => _push(
    ChatScreen(
      host: port,
      chatId: chatId,
      drafts: _drafts,
      now: widget.now,
      onOpenSend: _openSend,
      onHome: _toHome,
      onOpenCard: switch (widget.cards) {
        final cards? => (chat, card) => unawaited(
          _push(
            _botCard(
              cards,
              org: card.org,
              orgName: switch (chat.space) {
                Organization(:final name) => name,
                _ => card.org,
              },
              bot: card.bot,
              card: card.card,
              name: chat.botName,
              look: chat.look,
            ),
          ),
        ),
        null => null,
      },
    ),
  );

  void _toHome() {
    Navigator.of(context).popUntil((route) => route.isFirst);
    setState(() => _tab = AppTab.home);
  }

  void _openSend(String cardId) =>
      _push(SendScreen(host: widget.host, cardId: cardId, now: widget.now));

  void _openTasks(TasksPort tasks) => _push(
    TaskListScreen(
      tasks: tasks,
      now: widget.now,
      onOpen: (task) => _push(_taskScreen(tasks, task.key)),
      onNew: (orgs) =>
          _push(NewTaskScreen(tasks: tasks, orgs: orgs, now: widget.now)),
    ),
  );

  Widget _taskScreen(TasksPort tasks, TaskKey task) => TaskScreen(
    tasks: tasks,
    comments: widget.comments,
    cowork: widget.cowork,
    task: task,
    now: widget.now,
  );

  /// A question, answered where it stands, with a way to its task.
  Widget _questionScreen(TasksPort tasks, TaskKey task) => QuestionScreen(
    tasks: tasks,
    task: task,
    now: widget.now,
    onOpenTask: (context) => unawaited(
      Navigator.of(
        context,
      ).push(MaterialPageRoute<void>(builder: (_) => _taskScreen(tasks, task))),
    ),
  );

  /// A task that asks opens its question.
  void _openMine(TasksPort tasks, TaskSummary task) => _push(
    task.asks ? _questionScreen(tasks, task.key) : _taskScreen(tasks, task.key),
  );

  void _openSettings() => _push(
    SettingsScreen(
      lock: widget.lock,
      session: widget.session,
      devices: widget.devices,
      notices: widget.notices,
      now: widget.now,
      onRelink: _relink,
    ),
  );

  VoidCallback? get _relink => switch (widget.link) {
    null => null,
    final link => () => _openLink(link),
  };

  /// What opens a line of the Inbox, which marks its rows read. One
  /// that ended with nothing here to open is still read by pressing it.
  VoidCallback? _openLine(InboxLine line) {
    Future<void> read() async => await widget.inbox?.markRead([
      for (final row in line.rows)
        if (!row.read) row.id,
    ]);
    final VoidCallback open;
    final tasks = widget.tasks;
    if (seatOf(line, _waits) case final wait? when widget.seats != null) {
      open = () =>
          _push(SeatScreen(port: widget.seats!, wait: wait, now: widget.now));
    } else if (questionOf(line) case final task? when tasks != null) {
      open = () => _push(_questionScreen(tasks, task));
    } else if (commentOf(line) case final place? when widget.comments != null) {
      open = () => _push(_commentScreen(line, place, widget.comments!));
    } else if (pageOf(line) case final page?) {
      open = () => _push(
        PageScreen(
          port: widget.cowork,
          org: CoworkOrg(slug: page.org, name: page.orgName),
          id: page.id,
          now: widget.now,
        ),
      );
    } else if (taskOf(line) case final task? when tasks != null) {
      open = () => _push(_taskScreen(tasks, task));
    } else if (cardOf(line) case final card? when widget.cards != null) {
      open = () => _push(_cardScreen(line, card, widget.cards!));
    } else if (messageOf(line) case final talk? when widget.messages != null) {
      open = () => _push(
        _talkScreen(widget.messages!, talk.org, talk.orgName, talk.other),
      );
    } else if (line.head.mail case final mail?) {
      open = () => _push(_mailScreen(line.head, mail));
    } else if (line.head.what == InboxWhat.company) {
      open = () => _push(
        CompanyScreen(
          line: line,
          inbox: widget.inbox!,
          onOpenData: (org) => widget.session.openOrganization(
            org,
            OrganizationPage.companyData,
          ),
          now: widget.now,
        ),
      );
    } else if (line.rows.any((row) => row.ended && !row.read)) {
      // No screen closes after this, so the list is read again here.
      return () => unawaited(read().then((_) => widget.inbox?.refresh()));
    } else {
      return null;
    }
    return () {
      unawaited(read());
      open();
    };
  }

  Widget _cardScreen(
    InboxLine line,
    ({String org, String orgName, String bot, String card}) card,
    CardsPort cards,
  ) => _botCard(
    cards,
    org: card.org,
    orgName: card.orgName,
    bot: card.bot,
    card: card.card,
    name: line.head.from?.name ?? '',
    look: line.head.from?.look ?? const BotLook(BotColor.indigo),
  );

  Widget _botCard(
    CardsPort cards, {
    required String org,
    required String orgName,
    required String bot,
    required String card,
    required String name,
    required BotLook look,
  }) => CardScreen(
    cards: cards,
    org: org,
    orgName: orgName,
    bot: bot,
    card: card,
    name: name,
    look: look,
    now: widget.now,
    onOpenTask: switch (widget.tasks) {
      final tasks? => (context, task) => Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => _taskScreen(tasks, (org: org, id: task)),
        ),
      ),
      null => null,
    },
  );

  Widget _mailScreen(InboxRow row, OrgMail mail) => MailScreen(
    mail: mail,
    orgName: row.orgName ?? '',
    at: row.at,
    now: widget.now,
    onLink: (context, address) async {
      switch (readLink(address)) {
        case PageTarget(:final id):
          await Navigator.of(context).push(
            MaterialPageRoute<void>(
              builder: (_) => PageScreen(
                port: widget.cowork,
                org: CoworkOrg(slug: row.org!, name: row.orgName!),
                id: id,
                now: widget.now,
              ),
            ),
          );
        case WebTarget(:final url):
          await askToOpen(context, url, openInBrowser);
        case null:
      }
    },
  );

  Widget _commentScreen(
    InboxLine line,
    CommentPlace place,
    CommentsPort comments,
  ) {
    final from = line.head.from;
    final others = {for (final row in line.rows) ?row.from?.id}
      ..remove(from?.id);
    return CommentScreen(
      port: comments,
      place: place,
      title: line.head.title,
      from: from,
      others: others.length,
      now: widget.now,
      onOpenPlace: switch ((place.task, widget.tasks)) {
        (false, _) => (context) => Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => PageScreen(
              port: widget.cowork,
              org: CoworkOrg(slug: place.org, name: place.orgName),
              id: place.id,
              now: widget.now,
            ),
          ),
        ),
        (true, final tasks?) => (context) => Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => _taskScreen(tasks, (org: place.org, id: place.id)),
          ),
        ),
        (true, null) => null,
      },
      cowork: widget.cowork,
    );
  }

  /// Coming back, what was done on the screen shows.
  Future<void> _push(Widget screen) async {
    await Navigator.of(context)
        .push(MaterialPageRoute<void>(builder: (_) => screen));
    if (mounted) _readAgain();
  }

  @override
  Widget build(BuildContext context) => StreamBuilder<Home>(
    stream: _homes,
    initialData: _home,
    builder: (context, snapshot) => _screens(context, _home = snapshot.data),
  );

  Widget _screens(BuildContext context, Home? home) => StreamBuilder<TaskList>(
    stream: _tasks,
    initialData: _taskList,
    builder: (context, tasks) => StreamBuilder<InboxList>(
      stream: _inboxes,
      initialData: _inboxList,
      builder: (context, inbox) {
        // A read that failed keeps what was read before.
        _taskList = tasks.data ?? _taskList;
        _inboxList = inbox.data ?? _inboxList;
        return _shell(
          context,
          home,
          tasksUnread: tasks.hasError,
          inboxUnread: inbox.hasError,
        );
      },
    ),
  );

  Widget _shell(
    BuildContext context,
    Home? home, {
    required bool tasksUnread,
    required bool inboxUnread,
  }) {
    final words = Words.of(context);
    final mine = widget.tasks == null
        ? const <TaskSummary>[]
        : _taskList?.open.where((task) => task.inTurn).toList();
    final news = withSeats(
      widget.inbox == null ? const InboxList(counted: false) : _inboxList,
      _waits,
    );
    return StreamBuilder<ChatList>(
      stream: _chats,
      initialData: _latest,
      builder: (context, snapshot) {
        final chats = _latest = snapshot.data;
        final overlay = Theme.of(context).brightness == Brightness.dark
            ? SystemUiOverlayStyle.light
            : SystemUiOverlayStyle.dark;
        return PopScope(
          canPop: _tab == AppTab.home,
          onPopInvokedWithResult: (popped, _) {
            if (!popped) setState(() => _tab = AppTab.home);
          },
          child: AnnotatedRegion<SystemUiOverlayStyle>(
            value: overlay,
            child: Scaffold(
              body: SafeArea(
                bottom: false,
                child: _Below(
                  notice: switch (_changes.firstOrNull) {
                    final change? => ChangeNotice(
                      change,
                      onOpen: _openMethods,
                      onClose: () => _closeChange(change),
                    ),
                    null => null,
                  },
                  child: IndexedStack(
                    index: _tab.index,
                    children: [
                      HomeScreen(
                        home: home,
                        host: widget.host,
                        now: widget.now,
                        scroll: _scrolls[AppTab.home]!,
                        onOpenChat: _open,
                        onOpenSend: _openSend,
                        onLink: _relink,
                        onOpenSettings: _openSettings,
                        tasks: switch (_org) {
                          null => mine,
                          final org => [
                            ...?mine?.where((task) => task.org == org.slug),
                          ],
                        },
                        tasksUnread: tasksUnread,
                        taskGaps: _org == null
                            ? _taskList?.gaps ?? const Gaps()
                            : const Gaps(),
                        onOpenTasks: switch (widget.tasks) {
                          final tasks? => () => _openTasks(tasks),
                          null => null,
                        },
                        onWrite: switch (widget.messages) {
                          final port? when _canMessage => () => _write(port),
                          _ => null,
                        },
                        onOpenTask: switch (widget.tasks) {
                          final tasks? => (task) => _openMine(tasks, task),
                          null => null,
                        },
                        inbox: switch (_org) {
                          null => news,
                          final org => withSeats(
                            _orgInbox,
                            _waits,
                            org: org.slug,
                          ),
                        },
                        seatsUnread: switch (_seats?.unread.values) {
                          _ when _seatsUnread => words.seatUnread,
                          final names? when names.isNotEmpty =>
                            words.seatsUnreadOrgs(names.join(', ')),
                          _ => null,
                        },
                        inboxUnread: _org == null ? inboxUnread : _orgUnread,
                        orgs: _orgs,
                        org: _org,
                        onChooseOrg: () => unawaited(_chooseOrg(home)),
                        lineActions: (line) =>
                            actionsOf(line, mine ?? const [], widget.now()),
                        onLineAction: (line, action) =>
                            unawaited(_act(line, action)),
                        onHoldLine: (line, actions) =>
                            unawaited(_hold(line, actions)),
                        problem: _problem,
                        onOpenLine: _openLine,
                        onMoreNews: () => unawaited(widget.inbox?.more()),
                      ),
                      StreamBuilder<OrgChatList>(
                        stream: _orgChats,
                        initialData: _orgChatList,
                        builder: (context, theirs) => ChatListScreen(
                          chats: chats,
                          now: widget.now,
                          scroll: _scrolls[AppTab.chat]!,
                          onOpen: _open,
                          organizations: _orgChatList = theirs.data,
                          onOpenOrganization: switch (widget.orgChats) {
                            final port? => (id) => _openOrganization(port, id),
                            null => null,
                          },
                          differs: home is OtherListHome,
                          onRelink: _relink,
                        ),
                      ),
                      CoworkScreen(
                        port: widget.cowork,
                        now: widget.now,
                        scroll: _scrolls[AppTab.cowork]!,
                        shown: _tab == AppTab.cowork,
                        onOpenSettings: _openSettings,
                      ),
                    ],
                  ),
                ),
              ),
              bottomNavigationBar: BottomMenu(
                labels: {
                  AppTab.home: words.tabHome,
                  AppTab.chat: words.tabChat,
                  AppTab.cowork: words.tabCowork,
                },
                selected: _tab,
                onChoose: _choose,
                inset: _inset(context),
                waiting: homeCount(home, news, mine) ?? 0,
              ),
            ),
          ),
        );
      },
    );
  }

  /// Android's inset may hold buttons and is kept whole.
  double _inset(BuildContext context) {
    final inset = MediaQuery.viewPaddingOf(context).bottom;
    return Theme.of(context).platform == TargetPlatform.iOS
        ? min(inset, MenuMeasures.iosBottom)
        : inset;
  }
}

/// [child] with [notice] over it. The screens keep their place in the
/// tree whether or not there is one.
class _Below extends StatelessWidget {
  const _Below({required this.notice, required this.child});

  final Widget? notice;
  final Widget child;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      ?notice,
      Expanded(key: const ValueKey('screens'), child: child),
    ],
  );
}
