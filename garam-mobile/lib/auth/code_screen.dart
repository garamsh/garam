import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'form_input.dart';
import 'form_page.dart';
import 'refusal_words.dart';
import 'session_port.dart';

const _digits = 8;

/// The code mailed to an address, and the question a right one raises
/// where the address has an account already. The password and the name
/// are held in memory and go with the screens.
class CodeScreen extends StatefulWidget {
  const CodeScreen({
    super.key,
    required this.session,
    required this.email,
    required this.password,
    required this.name,
    required this.code,
  });

  final SessionPort session;
  final String email;
  final String password;
  final String name;
  final MailedCode code;

  @override
  State<CodeScreen> createState() => _CodeScreenState();
}

class _CodeScreenState extends State<CodeScreen> {
  final _typed = TextEditingController();
  late var _code = widget.code;
  var _again = false;
  var _exists = false;
  var _incomplete = false;
  var _busy = false;
  var _sending = false;
  SignInRefusal? _refused;

  @override
  void dispose() {
    _typed.dispose();
    super.dispose();
  }

  String get _entered => _typed.text.replaceAll(RegExp(r'[\s-]'), '');

  /// With a [name] the code makes the account; with none it replaces the
  /// password of the one there is.
  Future<void> _use({String? name}) async {
    if (_busy || _sending) return;
    final complete = RegExp('^[0-9]{$_digits}\$').hasMatch(_entered);
    setState(() {
      _incomplete = !complete;
      _refused = null;
      _busy = complete;
    });
    if (!complete) return;
    try {
      await _code.use(_entered, password: widget.password, name: name);
      TextInput.finishAutofillContext();
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        _exists = refusal.why == SignInRefusal.accountExists;
        _refused = _exists ? null : refusal.why;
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
      final code = await widget.session.mailCode(widget.email);
      if (!mounted) return;
      _typed.clear();
      setState(() {
        _code = code;
        _again = true;
        _sending = false;
      });
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _sending = false;
        _refused = refusal.why;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final sent = Padding(
      padding: const EdgeInsets.only(top: CodeMeasures.sentTop),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            widget.email,
            style: CodeMeasures.address.style(palette.foreground),
          ),
          if (!_exists)
            Semantics(
              liveRegion: true,
              child: Text(
                _again ? words.codeSentAgain : words.codeSent,
                style: CodeMeasures.sent.style(palette.foreground),
              ),
            ),
        ],
      ),
    );
    if (_exists) return _existing(words, palette.foreground, sent);
    final refused = _refused;
    // What is wrong with the code is said at its field.
    final atField = refused == SignInRefusal.codeRejected;
    return FormPage(
      title: words.checkEmail,
      children: [
        sent,
        FormInput(
          label: words.codeField,
          controller: _typed,
          hints: const [AutofillHints.oneTimeCode],
          keyboard: TextInputType.number,
          action: TextInputAction.done,
          onDone: () => _use(name: widget.name),
          error: _incomplete
              ? words.codeIncomplete
              : atField
              ? words.codeRejected
              : null,
          text: CodeMeasures.code,
        ),
        if (refused != null && !atField)
          FormRefusal(
            refusalWords(words, refused),
            top: FormMeasures.refusalTop,
          ),
        const SizedBox(height: FormMeasures.buttonTop),
        WideButton(
          label: _busy ? words.creating : words.confirm,
          primary: true,
          busy: _busy,
          onPressed: () => _use(name: widget.name),
        ),
        const SizedBox(height: FormMeasures.linkTop),
        Wrap(
          alignment: WrapAlignment.spaceBetween,
          children: [
            _link(
              _sending ? words.sendingCode : words.sendCodeAgain,
              _sendAgain,
            ),
            _link(words.otherEmail, () => Navigator.of(context).pop()),
          ],
        ),
      ],
    );
  }

  Widget _existing(Words words, Color ink, Widget sent) => FormPage(
    title: words.existsTitle,
    children: [
      sent,
      Padding(
        padding: const EdgeInsets.only(top: CodeMeasures.sayTop),
        child: Semantics(
          liveRegion: true,
          child: Text(words.existsBody, style: CodeMeasures.sent.style(ink)),
        ),
      ),
      const SizedBox(height: FormMeasures.buttonTop),
      WideButton(
        label: _busy ? words.changing : words.changeAndSignIn,
        primary: true,
        busy: _busy,
        onPressed: _use,
      ),
      const SizedBox(height: CodeMeasures.secondTop),
      WideButton(
        label: words.cancel,
        onPressed: () =>
            Navigator.of(context).popUntil((route) => route.isFirst),
      ),
    ],
  );

  Widget _link(String label, VoidCallback onPressed) => Semantics(
    container: true,
    button: true,
    child: InkWell(
      onTap: onPressed,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: FormMeasures.linkHeight),
        child: Center(
          widthFactor: 1,
          heightFactor: 1,
          child: Text(
            label,
            style: FormMeasures.link
                .style(paletteOf(context).foreground)
                .copyWith(decoration: TextDecoration.underline),
          ),
        ),
      ),
    ),
  );
}
