import 'package:flutter/material.dart';

import '../cowork/sign_out_warning.dart';
import '../auth/form_page.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'deletion_page.dart';
import 'deletion_port.dart';
import 'organization_row.dart';

/// What a person signed in to an account being deleted sees in place of
/// the app: when it is erased, or what holds that up, with keeping the
/// account and signing out.
class ClosingScreen extends StatefulWidget {
  const ClosingScreen({
    super.key,
    required this.port,
    required this.deletion,
    required this.now,
  });

  final DeletionPort port;

  /// One that was asked for.
  final AccountDeletion deletion;
  final DateTime Function() now;

  @override
  State<ClosingScreen> createState() => _ClosingScreenState();
}

class _ClosingScreenState extends State<ClosingScreen> {
  var _busy = false;
  var _erasing = false;
  var _unreached = false;

  Future<void> _keep() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _unreached = false;
    });
    try {
      await widget.port.keepAccount();
    } on DeletionRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _erasing = refusal.why == DeletionRefusal.erasing;
        _unreached = !_erasing;
      });
    }
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final deletion = widget.deletion;
    final due = deletion.dueAt!;
    final held =
        !_erasing && deletion.handOver.isNotEmpty && !due.isAfter(widget.now());
    return DeletionPage(
      back: false,
      title: _erasing
          ? words.erasing
          : held
          ? words.notErasedYet
          : words.erasedOn(due.toLocal()),
      actions: [
        if (_unreached) FormRefusal(words.unreachable),
        if (!_erasing)
          WideButton(
            label: words.keepAccount,
            primary: true,
            busy: _busy,
            onPressed: _keep,
          ),
        WideButton(
          label: words.signOut,
          onPressed: () => signOutWarned(context, widget.port.signOut),
        ),
      ],
      children: [
        Padding(
          padding: const EdgeInsets.only(top: DeletionMeasures.subtitleTop),
          child: Text(
            words.deletionAccount(deletion.nickname),
            style: DeletionMeasures.subtitle.style(palette.mutedForeground),
          ),
        ),
        if (held) ...[
          const SizedBox(height: DeletionMeasures.heldListTop),
          for (final each in deletion.handOver) OrganizationRow(each),
          DeletionLine(words.keepFirst, top: DeletionMeasures.heldAskTop),
        ],
      ],
    );
  }
}
