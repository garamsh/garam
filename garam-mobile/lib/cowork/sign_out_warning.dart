import 'package:flutter/material.dart';

import '../l10n/app_localizations.dart';
import 'cowork_words.dart';
import 'draft_store.dart';

/// Signs out, first saying which words that are not saved go with it.
Future<void> signOutWarned(
  BuildContext context,
  Future<void> Function() signOut,
) async {
  var kept = const <KeptDraft>[];
  try {
    kept = await Drafts.of(context)?.all() ?? const [];
  } catch (error) {
    // What cannot be read is no reason to keep a person signed in.
    debugPrint('drafts unread: ${error.runtimeType}');
  }
  if (kept.isNotEmpty) {
    if (!context.mounted) return;
    final words = Words.of(context);
    final leave = await showDialog<bool>(
      context: context,
      builder: (dialog) => AlertDialog.adaptive(
        content: Text(
          words.coworkSignOutAsk(
            [for (final draft in kept.take(3)) titleOf(draft.title, words)]
                .join(', '),
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialog).pop(false),
            child: Text(words.cancel),
          ),
          TextButton(
            onPressed: () => Navigator.of(dialog).pop(true),
            child: Text(words.signOut),
          ),
        ],
      ),
    );
    if (leave != true) return;
  }
  await signOut();
}
