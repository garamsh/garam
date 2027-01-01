/// What a screen calls the sender of an Inbox line.
library;

import '../l10n/app_localizations.dart';
import 'inbox_port.dart';

extension SenderName on InboxSender {
  /// One who deleted their account is named as one who left. An empty
  /// name does not say so: one who set none has it too.
  String called(Words words) => deleted ? words.messageLeft : name;
}
