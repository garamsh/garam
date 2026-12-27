import 'dart:async';

import 'package:flutter/material.dart';

import '../auth/apple_button.dart';
import '../auth/form_page.dart';
import '../auth/password_screen.dart';
import '../auth/provider_ways.dart';
import '../auth/refusal_words.dart';
import '../auth/session_port.dart';
import '../design/measures.dart';
import '../design/provider_colours.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'delete_confirm_screen.dart';
import 'delete_org_screen.dart';
import 'deletion_page.dart';
import 'deletion_port.dart';

/// Signing in once more, which asking for a deletion takes.
class DeleteLoginScreen extends StatefulWidget {
  const DeleteLoginScreen({super.key, required this.port, this.lost = false});

  final DeletionPort port;

  /// Whether a request went out and no answer came.
  final bool lost;

  @override
  State<DeleteLoginScreen> createState() => _DeleteLoginScreenState();
}

class _DeleteLoginScreenState extends State<DeleteLoginScreen> {
  Offers? _offers;
  var _busy = false;
  var _unreached = false;
  var _off = false;
  var _notNow = false;
  SignInRefusal? _refused;

  @override
  void initState() {
    super.initState();
    unawaited(_read());
  }

  Future<void> _read() async {
    setState(() => _unreached = false);
    try {
      // Read while the session is surely live: it says who this is.
      await widget.port.deletion();
    } on DeletionRefused {
      // A session that may have ended with the request still signs in.
    }
    try {
      final offers = await widget.port.offers();
      if (mounted) setState(() => _offers = offers);
    } on SignInRefused {
      if (mounted) setState(() => _unreached = true);
    }
  }

  /// What deleting would do now, as the next screen.
  Future<void> _next() async {
    setState(() => _busy = true);
    try {
      final read = await widget.port.deletion();
      // Asked for already: the app shows that in this screen's place.
      if (read.dueAt != null) return;
      if (!read.offered) {
        setState(() {
          _busy = false;
          _off = true;
        });
        return;
      }
      final member =
          read.handOver.isEmpty && await widget.port.inOrganization();
      if (!mounted) return;
      unawaited(
        Navigator.of(context).pushReplacement(
          MaterialPageRoute<void>(
            builder: (_) => read.handOver.isEmpty
                ? DeleteConfirmScreen(
                    port: widget.port,
                    deletion: read,
                    member: member,
                  )
                : DeleteOrgScreen(
                    port: widget.port,
                    nickname: read.nickname,
                    organizations: read.handOver,
                  ),
          ),
        ),
      );
    } on DeletionRefused catch (refusal) {
      if (mounted) {
        setState(() {
          _busy = false;
          if (refusal.why == DeletionRefusal.unreachable) {
            _refused = SignInRefusal.unreachable;
          } else {
            _notNow = true;
          }
        });
      }
    }
  }

  Future<void> _with(SignInWith way) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _refused = null;
    });
    try {
      if (await widget.port.signInAgainWith(way)) {
        if (mounted) await _next();
        return;
      }
    } on SignInRefused catch (refusal) {
      _refused = refusal.why;
    }
    if (mounted) setState(() => _busy = false);
  }

  void _password() {
    setState(() => _refused = null);
    unawaited(
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (screen) => PasswordScreen(
            signIn: widget.port.signInAgain,
            onSignedIn: () {
              Navigator.of(screen).pop();
              unawaited(_next());
            },
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final offers = _offers;
    final apple = offers?.ways.contains(SignInWith.apple) ?? false;
    final edge = ProviderColours.edgeBeside(Theme.of(context).brightness);
    return DeletionPage(
      title: words.deleteAccount,
      gap: apple ? DeletionMeasures.providerGap : DeletionMeasures.buttonGap,
      actions: [
        if (_refused case final why?) FormRefusal(refusalWords(words, why)),
        if (_off) FormRefusal(words.deletionOff),
        if (_notNow) FormRefusal(words.deletionNotNow),
        if (_unreached) ...[
          FormRefusal(words.unreachable),
          WideButton(label: words.retry, onPressed: _read),
        ],
        if (offers != null && !_off) ...[
          if (apple)
            AppleButton(busy: _busy, onPressed: () => _with(SignInWith.apple)),
          if (offers.ways.contains(SignInWith.google))
            GoogleButton(
              label: words.signInGoogle,
              beside: apple,
              busy: _busy,
              onPressed: () => _with(SignInWith.google),
            ),
          WideButton(
            label: words.signInPassword,
            height: apple
                ? StartMeasures.appleButtonHeight
                : ButtonMeasures.tallHeight,
            text: apple ? StartMeasures.appleRowLabel : ButtonMeasures.label,
            edge: offers.ways.isEmpty ? null : edge,
            busy: _busy,
            onPressed: _password,
          ),
        ],
      ],
      children: [
        Padding(
          padding: const EdgeInsets.only(top: DeletionMeasures.subtitleTop),
          child: Text(
            widget.lost ? words.deletionUnsure : words.deleteSignInAgain,
            style: DeletionMeasures.subtitle.style(palette.mutedForeground),
          ),
        ),
      ],
    );
  }
}
