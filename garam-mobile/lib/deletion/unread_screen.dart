import 'package:flutter/material.dart';

import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'deletion_page.dart';

/// Stands where the app would, while how the account stands is not read:
/// it may be one being deleted.
class UnreadScreen extends StatefulWidget {
  const UnreadScreen({
    super.key,
    required this.unavailable,
    required this.onRetry,
    required this.onSignOut,
  });

  /// Whether garam answered that it cannot tell for now.
  final bool unavailable;
  final Future<void> Function() onRetry;
  final VoidCallback onSignOut;

  @override
  State<UnreadScreen> createState() => _UnreadScreenState();
}

class _UnreadScreenState extends State<UnreadScreen> {
  var _busy = false;

  Future<void> _retry() async {
    if (_busy) return;
    setState(() => _busy = true);
    await widget.onRetry();
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return DeletionPage(
      back: false,
      title: widget.unavailable ? words.accountNotNow : words.accountUnread,
      actions: [
        WideButton(
          label: words.retry,
          primary: true,
          busy: _busy,
          onPressed: _retry,
        ),
        WideButton(label: words.signOut, onPressed: widget.onSignOut),
      ],
      children: const [],
    );
  }
}
