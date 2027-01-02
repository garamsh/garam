import 'dart:async';

import '../cowork/sign_out_warning.dart';

import 'package:flutter/material.dart';

import '../deletion/closing_screen.dart';
import '../design/theme.dart';
import '../deletion/unread_screen.dart';
import 'start_screen.dart';
import '../deletion/deletion_port.dart';
import '../sign_ins/ways_port.dart';

/// Shows [child] to who is signed in, the first screen to who is not, and
/// to an account being deleted what can still be done with it.
class SessionGate extends StatefulWidget {
  const SessionGate({
    super.key,
    required this.session,
    required this.child,
    this.now = DateTime.now,
  });

  final WaysPort session;
  final Widget child;
  final DateTime Function() now;

  @override
  State<SessionGate> createState() => _SessionGateState();
}

class _SessionGateState extends State<SessionGate> {
  late bool? _signedIn = widget.session.signedIn;
  late var _leaving = widget.session.leaving;

  /// The deletion that was asked for, while there is one.
  AccountDeletion? _closing;

  /// A sign-in that is not yet known to open the app.
  var _fresh = false;

  /// Why how the account stands was not read, where the app cannot be
  /// shown without it.
  DeletionRefusal? _unread;

  /// Counts the reads, so that only the latest one is taken.
  var _asked = 0;

  @override
  void initState() {
    super.initState();
    widget.session.addListener(_changed);
    if (_signedIn == true) unawaited(_read());
  }

  @override
  void dispose() {
    widget.session.removeListener(_changed);
    super.dispose();
  }

  /// A screen opened on one side of a sign-in does not stay over the
  /// other.
  void _changed() {
    final leaving = widget.session.leaving;
    if (leaving != _leaving) {
      if (leaving) Navigator.of(context).popUntil((route) => route.isFirst);
      setState(() => _leaving = leaving);
    }
    // Nothing is read for a session that is ending.
    if (leaving) return;
    final signedIn = widget.session.signedIn;
    if (signedIn != _signedIn) {
      Navigator.of(context).popUntil((route) => route.isFirst);
      setState(() {
        _fresh = _signedIn == false && signedIn == true;
        _signedIn = signedIn;
        _closing = null;
        _unread = null;
      });
    }
    // Asked again for a session that stays: signing in once more, or
    // taking a request back, changes how its account stands.
    if (signedIn == true) unawaited(_read());
  }

  Future<void> _read() async {
    final asked = ++_asked;
    var closing = _closing;
    DeletionRefusal? unread;
    try {
      final deletion = await widget.session.deletion();
      closing = deletion.dueAt == null ? null : deletion;
    } on DeletionRefused catch (refusal) {
      // After a sign-in, or a deletion that was shown, nothing says the
      // app may open. A deployment that takes no request has none to show.
      // Otherwise what was shown stays.
      final must = _fresh || _closing != null || _unread != null;
      if (refusal.why == DeletionRefusal.off) {
        closing = null;
      } else if (must) {
        unread = refusal.why;
      }
    }
    if (!mounted || asked != _asked || _signedIn != true) return;
    if (closing != null && _closing == null) {
      Navigator.of(context).popUntil((route) => route.isFirst);
    }
    setState(() {
      _closing = closing;
      _unread = unread;
      _fresh = false;
    });
  }

  @override
  Widget build(BuildContext context) {
    final blank = ColoredBox(color: paletteOf(context).background);
    return switch (_signedIn) {
      null => blank,
      true when _leaving => blank,
      false => StartScreen(
        session: widget.session,
        unsure: widget.session.deletionUnsure,
      ),
      true when _fresh => blank,
      true when _unread != null => UnreadScreen(
        unavailable: _unread == DeletionRefusal.unavailable,
        onRetry: _read,
        onSignOut: () => signOutWarned(context, widget.session.signOut),
      ),
      true => switch (_closing) {
        null => widget.child,
        final closing => ClosingScreen(
          port: widget.session,
          deletion: closing,
          now: widget.now,
        ),
      },
    };
  }
}
