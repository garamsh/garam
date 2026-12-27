import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../chat/chat_list_screen.dart';
import '../chat/chat_screen.dart';
import '../cowork/cowork_screen.dart';
import '../design/measures.dart';
import '../home/home_screen.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'bottom_menu.dart';

enum AppTab { home, chat, cowork }

/// The three screens of the bottom menu. Each keeps its place while
/// another is shown; back leads home, then leaves the app.
class TabShell extends StatefulWidget {
  const TabShell({
    super.key,
    required this.host,
    required this.startTab,
    required this.now,
  });

  final HostPort host;
  final AppTab startTab;
  final DateTime Function() now;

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

  @override
  void dispose() {
    for (final scroll in _scrolls.values) {
      scroll.dispose();
    }
    super.dispose();
  }

  /// Choosing the shown tab again goes back to its top.
  void _choose(AppTab tab) {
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

  void _open(String chatId) => Navigator.of(context).push(
    MaterialPageRoute<void>(
      builder: (_) =>
          ChatScreen(host: widget.host, chatId: chatId, now: widget.now),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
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
                child: IndexedStack(
                  index: _tab.index,
                  children: [
                    HomeScreen(chats: chats),
                    ChatListScreen(
                      chats: chats,
                      now: widget.now,
                      scroll: _scrolls[AppTab.chat]!,
                      onOpen: _open,
                    ),
                    CoworkScreen(chats: chats),
                  ],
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
