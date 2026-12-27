import 'dart:async';

import 'package:flutter/material.dart';

import '../auth/form_page.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'delete_login_screen.dart';
import 'delete_org_screen.dart';
import 'deletion_page.dart';
import 'deletion_port.dart';

/// What deleting the account does, asked about once more.
class DeleteConfirmScreen extends StatefulWidget {
  const DeleteConfirmScreen({
    super.key,
    required this.port,
    required this.deletion,
    required this.member,
  });

  final DeletionPort port;
  final AccountDeletion deletion;

  /// Whether the person is in an organization.
  final bool member;

  @override
  State<DeleteConfirmScreen> createState() => _DeleteConfirmScreenState();
}

class _DeleteConfirmScreenState extends State<DeleteConfirmScreen> {
  var _busy = false;
  DeletionRefusal? _refused;

  Future<void> _delete() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _refused = null;
    });
    try {
      // Once it stands the app leaves every screen of the session.
      await widget.port.requestDeletion();
    } on DeletionRefused catch (refusal) {
      if (!mounted) return;
      switch (refusal.why) {
        // Neither is said to have failed: signing in again shows how it
        // stands.
        case DeletionRefusal.signInAgain || DeletionRefusal.unanswered:
          _instead(
            DeleteLoginScreen(
              port: widget.port,
              lost: refusal.why == DeletionRefusal.unanswered,
            ),
          );
        case DeletionRefusal.lastOwner:
          _instead(
            DeleteOrgScreen(
              port: widget.port,
              nickname: widget.deletion.nickname,
              organizations: refusal.organizations,
            ),
          );
        case DeletionRefusal.erasing ||
            DeletionRefusal.off ||
            DeletionRefusal.unavailable ||
            DeletionRefusal.unreachable:
          setState(() {
            _busy = false;
            _refused = refusal.why;
          });
      }
    }
  }

  void _instead(Widget screen) => unawaited(
    Navigator.of(context)
        .pushReplacement(MaterialPageRoute<void>(builder: (_) => screen)),
  );

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final deletion = widget.deletion;
    // A request that is out is waited for: leaving would drop what it
    // answers.
    return PopScope(
      canPop: !_busy,
      child: DeletionPage(
        title: words.deleteAccount,
        actions: [
          if (_refused case final why?)
            FormRefusal(switch (why) {
              DeletionRefusal.erasing => words.accountErasing,
              DeletionRefusal.off => words.deletionOff,
              _ => words.unreachable,
            }),
          Row(
            spacing: DeletionMeasures.buttonGap,
            children: [
              Expanded(
                child: WideButton(
                  label: words.cancel,
                  busy: _busy,
                  onPressed: () => Navigator.of(context).maybePop(),
                ),
              ),
              Expanded(
                child: WideButton(
                  label: words.deleteAccount,
                  primary: true,
                  fill: palette.danger,
                  ink: palette.background,
                  busy: _busy,
                  onPressed: _delete,
                ),
              ),
            ],
          ),
        ],
        children: [
          Padding(
            padding: const EdgeInsets.only(top: DeletionMeasures.lineGap),
            child: Text(
              words.deletionAccount(deletion.nickname),
              style: DeletionMeasures.account.style(palette.foreground),
            ),
          ),
          DeletionLine(words.deletionLine),
          DeletionLine(words.deletionKeep),
          if (deletion.connections > 0)
            DeletionLine(words.deletionServices(deletion.connections)),
          DeletionLine(words.deletionStays),
          if (widget.member) DeletionLine(words.deletionPages),
          DeletionLine(words.deletionPc),
          if (deletion.appleByHand) DeletionLine(words.deletionApple),
        ],
      ),
    );
  }
}
