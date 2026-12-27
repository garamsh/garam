import 'package:flutter/widgets.dart';

import '../design/notice.dart';
import '../design/screen_header.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

class HomeScreen extends StatelessWidget {
  const HomeScreen({super.key, required this.chats});

  /// Null until the port has answered.
  final ChatList? chats;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ScreenHeader(words.titleYourTurn),
        if (chats is NoHost) Expanded(child: Notice(words.noHost)),
      ],
    );
  }
}
