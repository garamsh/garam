import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'apple_button.dart';
import 'form_input.dart';
import 'form_page.dart';
import 'provider_ways.dart';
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
    this.ways = const {},
  });

  final SessionPort session;
  final String email;
  final String password;
  final String name;
  final MailedCode code;

  /// The providers this phone can sign in with.
  final Set<SignInWith> ways;

  @override
  State<CodeScreen> createState() => _CodeScreenState();
}

class _CodeScreenState extends State<CodeScreen> {
  final _typed = TextEditingController();
  late var _code = widget.code;
  var _again = false;
  var _exists = false;

  /// The providers the address's accounts were made with, where they have
  /// no password.
  var _elsewhere = const <SignInWith>{};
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
  Future<void> _use({String? name, bool separate = false}) async {
    if (_busy || _sending) return;
    final complete = RegExp('^[0-9]{$_digits}\$').hasMatch(_entered);
    setState(() {
      _incomplete = !complete;
      _refused = null;
      _busy = complete;
    });
    if (!complete) return;
    try {
      await _code.use(
        _entered,
        password: widget.password,
        name: name,
        separate: separate,
      );
      TextInput.finishAutofillContext();
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        // What refuses replacing the password is said where it was asked.
        _exists =
            refusal.why == SignInRefusal.accountExists ||
            (_exists && name == null);
        _elsewhere = refusal.accounts;
        _refused =
            refusal.why == SignInRefusal.accountExists || _elsewhere.isNotEmpty
            ? null
            : refusal.why;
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

  Future<void> _provider(SignInWith way) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _refused = null;
    });
    final refused = await signInWithProvider(context, widget.session, way);
    if (!mounted) return;
    setState(() {
      _busy = false;
      _refused = refused;
    });
  }

  /// What was sent cannot be taken back, so no way out is open until it
  /// is answered.
  @override
  Widget build(BuildContext context) =>
      PopScope(canPop: !_busy, child: _page(context));

  Widget _page(BuildContext context) {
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
          if (!_exists && _elsewhere.isEmpty)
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
    if (_elsewhere.isNotEmpty) {
      return _madeElsewhere(words, sent);
    }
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
      if (_refused case final why?)
        FormRefusal(refusalWords(words, why), top: FormMeasures.refusalTop),
      // Which password signs in is not known, so signing in is the way.
      if (_refused == SignInRefusal.passwordUnsure)
        Padding(
          padding: const EdgeInsets.only(top: FormMeasures.linkTop),
          child: Align(
            alignment: Alignment.centerLeft,
            child: FormLink(
              words.backToSignIn,
              onPressed: () =>
                  Navigator.of(context).popUntil((route) => route.isFirst),
            ),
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
        busy: _busy,
        onPressed: () =>
            Navigator.of(context).popUntil((route) => route.isFirst),
      ),
    ],
  );

  /// Accounts made with a provider have the address: sign in to one, or
  /// make another.
  Widget _madeElsewhere(Words words, Widget sent) {
    final palette = paletteOf(context);
    final iPhone = Theme.of(context).platform == TargetPlatform.iOS;
    // Apple signs nobody in on a phone that has no button for it.
    final here = [
      for (final way in SignInWith.values)
        if (_elsewhere.contains(way) && widget.ways.contains(way)) way,
    ];
    return FormPage(
      title: words.existsTitle,
      children: [
        sent,
        Padding(
          padding: const EdgeInsets.only(top: CodeMeasures.sayTop),
          child: Semantics(
            liveRegion: true,
            child: Text(
              madeElsewhereWords(
                words,
                _elsewhere,
                here: here.isNotEmpty,
                iPhone: iPhone,
              ),
              style: CodeMeasures.sent.style(palette.foreground),
            ),
          ),
        ),
        if (_refused case final why?)
          FormRefusal(refusalWords(words, why), top: FormMeasures.refusalTop),
        const SizedBox(height: CodeMeasures.madeWithTop),
        for (final way in here) ...[
          if (way == SignInWith.apple)
            AppleButton(busy: _busy, onPressed: () => _provider(way))
          else
            GoogleButton(
              label: words.signInGoogle,
              beside: widget.ways.contains(SignInWith.apple),
              busy: _busy,
              onPressed: () => _provider(way),
            ),
          const SizedBox(height: CodeMeasures.secondTop),
        ],
        WideButton(
          label: _busy ? words.creating : words.createSeparate,
          busy: _busy,
          onPressed: () => _use(name: widget.name, separate: true),
        ),
      ],
    );
  }
}
