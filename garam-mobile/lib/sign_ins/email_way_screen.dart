import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../auth/form_input.dart';
import '../auth/form_page.dart';
import '../auth/register_screen.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'method_words.dart';
import 'ways_port.dart';

/// Runs a request that adds, signing in again where garam asks. It
/// answers whether the request went through.
typedef SendFresh = Future<bool> Function(Future<void> Function() send);

const _digits = 8;

/// What became of connecting an address.
enum EmailAdded {
  /// garam took it.
  connected,

  /// An address was connected already after a try whose answer was lost:
  /// if that try was taken, the password is the one typed then.
  firstPassword,

  /// An address was connected already, and this one was not added.
  already,
}

/// The address to connect. It pops what became of it.
class EmailWayScreen extends StatefulWidget {
  const EmailWayScreen({
    super.key,
    required this.port,
    required this.asksPassword,
    required this.send,
  });

  final WaysPort port;

  /// Whether the account has no password yet.
  final bool asksPassword;
  final SendFresh send;

  @override
  State<EmailWayScreen> createState() => _EmailWayScreenState();
}

class _EmailWayScreenState extends State<EmailWayScreen> {
  final _email = TextEditingController();
  var _busy = false;
  var _incomplete = false;
  MethodRefusal? _refused;

  @override
  void dispose() {
    _email.dispose();
    super.dispose();
  }

  Future<void> _mail() async {
    if (_busy) return;
    final email = _email.text.trim();
    final written = mailable.hasMatch(email);
    setState(() {
      _incomplete = !written;
      _refused = null;
      _busy = written;
    });
    if (!written) return;
    try {
      final code = await widget.port.mailWayCode(email);
      if (!mounted) return;
      setState(() => _busy = false);
      final added = await Navigator.of(context).push<EmailAdded>(
        MaterialPageRoute(
          builder: (_) => _WayCodeScreen(
            port: widget.port,
            email: email,
            code: code,
            asksPassword: widget.asksPassword,
            send: widget.send,
          ),
        ),
      );
      if (added != null && mounted) Navigator.of(context).pop(added);
    } on MethodRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        _refused = refusal.why;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return FormPage(
      title: words.connectEmail,
      children: [
        FormInput(
          label: words.emailField,
          controller: _email,
          hints: const [AutofillHints.email],
          keyboard: TextInputType.emailAddress,
          action: TextInputAction.done,
          onDone: _mail,
          locked: _busy,
          error: _incomplete ? words.emailRefused : null,
        ),
        if (_refused case final why?)
          FormRefusal(
            methodRefusalWords(words, why),
            top: FormMeasures.refusalTop,
          ),
        const SizedBox(height: FormMeasures.buttonTop),
        WideButton(
          label: _busy ? words.sendingCode : words.sendCode,
          primary: true,
          busy: _busy,
          onPressed: _mail,
        ),
      ],
    );
  }
}

/// The code mailed to the address, and the password of an account that
/// has none.
class _WayCodeScreen extends StatefulWidget {
  const _WayCodeScreen({
    required this.port,
    required this.email,
    required this.code,
    required this.asksPassword,
    required this.send,
  });

  final WaysPort port;
  final String email;
  final MailedWay code;
  final bool asksPassword;
  final SendFresh send;

  @override
  State<_WayCodeScreen> createState() => _WayCodeScreenState();
}

class _WayCodeScreenState extends State<_WayCodeScreen> {
  final _typed = TextEditingController();
  final _password = TextEditingController();
  late final _address = TextEditingController(text: widget.email);
  late var _code = widget.code;
  var _again = false;
  var _busy = false;
  var _sending = false;
  var _incomplete = false;
  String? _passwordError;
  MethodRefusal? _refused;

  /// Whether an earlier try got no answer, so garam may have taken it.
  var _lost = false;

  @override
  void dispose() {
    _typed.dispose();
    _password.dispose();
    _address.dispose();
    super.dispose();
  }

  Future<void> _add() async {
    if (_busy || _sending) return;
    final words = Words.of(context);
    final entered = _typed.text.replaceAll(RegExp(r'[\s-]'), '');
    final complete = RegExp('^[0-9]{$_digits}\$').hasMatch(entered);
    final password = widget.asksPassword ? _password.text : null;
    final wrong = switch (password) {
      null => null,
      final p when p.runes.length < passwordFloor => words.passwordShort,
      final p when utf8.encode(p).length > passwordCeiling =>
        words.passwordLong,
      _ => null,
    };
    setState(() {
      _incomplete = !complete;
      _passwordError = wrong;
      _refused = null;
      _busy = complete && wrong == null;
    });
    if (!_busy) return;
    try {
      final added = await widget.send(
        () => _code.add(entered, password: password),
      );
      if (!mounted) return;
      if (!added) {
        setState(() => _busy = false);
        return;
      }
      TextInput.finishAutofillContext();
      Navigator.of(context).pop(EmailAdded.connected);
    } on MethodRefused catch (refusal) {
      if (!mounted) return;
      if (refusal.why == MethodRefusal.exists) {
        Navigator.of(context).pop(switch ((_lost, widget.asksPassword)) {
          (false, _) => EmailAdded.already,
          (true, false) => EmailAdded.connected,
          (true, true) => EmailAdded.firstPassword,
        });
        return;
      }
      _lost |= refusal.why == MethodRefusal.unreachable;
      setState(() {
        _busy = false;
        _refused = refusal.why;
      });
    }
  }

  Future<void> _sendAgain() async {
    if (_busy || _sending) return;
    setState(() {
      _sending = true;
      _incomplete = false;
      _refused = null;
    });
    try {
      final code = await widget.port.mailWayCode(widget.email);
      if (!mounted) return;
      _typed.clear();
      setState(() {
        _code = code;
        _again = true;
        _sending = false;
      });
    } on MethodRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _sending = false;
        _refused = refusal.why;
      });
    }
  }

  /// What was sent cannot be taken back, so no way out is open until it
  /// is answered.
  @override
  Widget build(BuildContext context) =>
      PopScope(canPop: !_busy, child: _page(context));

  Widget _page(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final refused = _refused;
    final atField = refused == MethodRefusal.codeRejected;
    return AutofillGroup(
      onDisposeAction: AutofillContextAction.cancel,
      child: FormPage(
        title: words.checkEmail,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: CodeMeasures.sentTop),
            child: Text(
              widget.email,
              style: CodeMeasures.address.style(palette.foreground),
            ),
          ),
          Semantics(
            liveRegion: true,
            child: Text(
              _again ? words.codeSentAgain : words.codeSent,
              style: CodeMeasures.sent.style(palette.foreground),
            ),
          ),
          FormInput(
            label: words.codeField,
            controller: _typed,
            hints: const [AutofillHints.oneTimeCode],
            keyboard: TextInputType.number,
            locked: _busy,
            error: _incomplete
                ? words.codeIncomplete
                : atField
                ? words.codeRejected
                : null,
            text: CodeMeasures.code,
          ),
          // The address the new password is kept under.
          if (widget.asksPassword)
            Offstage(
              child: ExcludeFocus(
                child: ExcludeSemantics(
                  child: TextField(
                    controller: _address,
                    readOnly: true,
                    autofillHints: const [
                      AutofillHints.username,
                      AutofillHints.email,
                    ],
                  ),
                ),
              ),
            ),
          if (widget.asksPassword)
            FormInput(
              label: words.newPasswordField,
              controller: _password,
              hints: const [AutofillHints.newPassword],
              secret: true,
              locked: _busy,
              action: TextInputAction.done,
              onDone: _add,
              hint: words.passwordHint,
              error: _passwordError,
            ),
          if (refused != null && !atField)
            FormRefusal(
              // A request this app checked is refused for what it says.
              refused == MethodRefusal.notTaken
                  ? widget.asksPassword
                        ? words.addressOrPasswordRefused
                        : words.addressRefused
                  : methodRefusalWords(words, refused),
              top: FormMeasures.refusalTop,
            ),
          const SizedBox(height: FormMeasures.buttonTop),
          WideButton(
            label: _busy ? words.connecting : words.connectEmail,
            primary: true,
            busy: _busy,
            onPressed: _add,
          ),
          const SizedBox(height: FormMeasures.linkTop),
          Wrap(
            alignment: WrapAlignment.spaceBetween,
            children: [
              FormLink(
                _sending ? words.sendingCode : words.sendCodeAgain,
                onPressed: _sendAgain,
              ),
              FormLink(
                words.otherEmail,
                onPressed: _busy ? null : () => Navigator.of(context).pop(),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
