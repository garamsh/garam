import 'package:flutter/material.dart';

import '../design/theme.dart';
import 'session_port.dart';
import 'start_screen.dart';

/// Shows [child] to who is signed in and the first screen to who is not.
class SessionGate extends StatefulWidget {
  const SessionGate({super.key, required this.session, required this.child});

  final SessionPort session;
  final Widget child;

  @override
  State<SessionGate> createState() => _SessionGateState();
}

class _SessionGateState extends State<SessionGate> {
  late bool? _signedIn = widget.session.signedIn;

  @override
  void initState() {
    super.initState();
    widget.session.addListener(_changed);
  }

  @override
  void dispose() {
    widget.session.removeListener(_changed);
    super.dispose();
  }

  /// A screen opened on one side of a sign-in does not stay over the
  /// other.
  void _changed() {
    final signedIn = widget.session.signedIn;
    if (signedIn == _signedIn) return;
    Navigator.of(context).popUntil((route) => route.isFirst);
    setState(() => _signedIn = signedIn);
  }

  @override
  Widget build(BuildContext context) => switch (_signedIn) {
    null => ColoredBox(color: paletteOf(context).background),
    false => StartScreen(session: widget.session),
    true => widget.child,
  };
}
