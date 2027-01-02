/// How Cowork says when something changed, how big a file is and why
/// something is not shown.
library;

import 'package:intl/intl.dart';

import '../design/icons.dart';
import '../l10n/app_localizations.dart';
import 'cowork_port.dart';

/// Minutes and hours today, "Yesterday", the weekday within a week, else
/// the date.
String changedAgo(DateTime at, DateTime now, Words words) {
  final day = DateTime(at.year, at.month, at.day);
  if (day == DateTime(now.year, now.month, now.day)) {
    final gone = now.difference(at);
    if (gone.inMinutes < 1) return words.coworkJustNow;
    if (gone.inHours < 1) return words.coworkMinutes(gone.inMinutes);
    return words.coworkHours(gone.inHours);
  }
  if (day == DateTime(now.year, now.month, now.day - 1)) return words.yesterday;
  if (day.isAfter(DateTime(now.year, now.month, now.day - 7))) {
    return DateFormat.EEEE(words.localeName).format(at);
  }
  return DateFormat.MMMd(words.localeName).format(at);
}

/// The head of the day [at] falls on.
String dayHead(DateTime at, DateTime now, Words words) {
  final day = DateTime(at.year, at.month, at.day);
  if (!day.isBefore(DateTime(now.year, now.month, now.day))) {
    return words.coworkToday;
  }
  if (day == DateTime(now.year, now.month, now.day - 1)) return words.yesterday;
  if (day.isAfter(DateTime(now.year, now.month, now.day - 7))) {
    return words.coworkWeek;
  }
  return words.coworkEarlier;
}

/// A count of bytes, as the desktop says it.
String sizeOf(int bytes) {
  if (bytes < 1024) return '$bytes B';
  const units = ['KB', 'MB', 'GB'];
  var value = bytes / 1024;
  var unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  final shown = unit == 0 ? '${value.round()}' : value.toStringAsFixed(1);
  return '$shown ${units[unit]}';
}

String titleOf(String title, Words words) =>
    title.isEmpty ? words.coworkUntitled : title;

String whyNot(CoworkWhy why, Words words) => switch (why) {
  CoworkWhy.offline => words.coworkOffline,
  // The last three are answers to a change, which no list or page is read
  // with.
  CoworkWhy.failed ||
  CoworkWhy.changed ||
  CoworkWhy.refused => words.coworkFailed,
  CoworkWhy.gone || CoworkWhy.denied => words.coworkGone,
  CoworkWhy.off => words.coworkOff,
  CoworkWhy.noOrg => words.coworkNoOrg,
};

/// What is said over what was read before.
String staleSays(CoworkWhy why, Words words) =>
    why == CoworkWhy.offline ? words.coworkStale : words.coworkFailed;

/// Whether asking again can end otherwise.
bool canRetry(CoworkWhy why) =>
    why == CoworkWhy.offline || why == CoworkWhy.failed;

LineIcon iconOf(CoworkEntry entry) {
  if (entry.kind == CoworkKind.folder) return LineIcon.folder;
  final type = entry.file?.mediaType;
  if (type == null) return LineIcon.document;
  if (type.startsWith('image/')) return LineIcon.image;
  if (type.startsWith('text/') || type == 'application/pdf') {
    return LineIcon.document;
  }
  return LineIcon.paperclip;
}
