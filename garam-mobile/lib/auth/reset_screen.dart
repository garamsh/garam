import 'dart:async';
import 'dart:convert';

import 'package:flutter/gestures.dart';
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
import 'tick_row.dart';

// garam's own bounds (ADR-0421 of garam-server).
const _digits = 8;
const _passwordFloor = 15;
const _passwordCeiling = 128;
const _nameCeiling = 100;

/// The mailed code and the new password. A right code signs the person
/// in; where the address has no account one is made, and where only
/// Google or Apple accounts have it the person is sent to those. What
/// is typed lives in this screen alone and goes with it.
class ResetScreen extends StatefulWidget {
  const ResetScreen({
    super.key,
    required this.session,
    required this.email,
    required this.code,
    this.ways = const {},
  });

  final SessionPort session;
  final String email;
  final MailedCode code;
  final Set<SignInWith> ways;

  @override
  State<ResetScreen> createState() => _ResetScreenState();
}

class _ResetScreenState extends State<ResetScreen> {
  final _typed = TextEditingController();
  final _password = TextEditingController();
  final _name = TextEditingController();
  late final _address = TextEditingController(text: widget.email);
  late final _terms = TapGestureRecognizer()
    ..onTap = () => unawaited(
      widget.session.read(
        LegalPage.terms,
        korean: Localizations.localeOf(context).languageCode == 'ko',
      ),
    );
  late var _code = widget.code;
  var _again = false;

  /// The address has no account, so the code makes one.
  var _absent = false;
  var _elsewhere = const <SignInWith>{};
  var _aged = false;
  var _agreed = false;
  var _asked = false;
  var _busy = false;
  var _sending = false;
  String? _codeError;
  String? _passwordError;
  String? _nameError;
  SignInRefusal? _refused;

  @override
  void dispose() {
    _typed.dispose();
    _password.dispose();
    _name.dispose();
    _address.dispose();
    _terms.dispose();
    super.dispose();
  }

  Future<void> _use() async {
    if (_busy || _sending) return;
    final words = Words.of(context);
    final code = _typed.text.replaceAll(RegExp(r'[\s-]'), '');
    final password = _password.text;
    final name = _name.text.trim();
    setState(() {
      _refused = null;
      _codeError = RegExp('^[0-9]{$_digits}\$').hasMatch(code)
          ? null
          : words.codeIncomplete;
      _passwordError = password.runes.length < _passwordFloor
          ? words.passwordShort
          : utf8.encode(password).length > _passwordCeiling
          ? words.passwordLong
          : null;
      _nameError = _absent && (name.isEmpty || name.runes.length > _nameCeiling)
          ? words.nameRefused
          : null;
      _asked = _absent;
    });
    if ((_codeError ?? _passwordError ?? _nameError) != null) return;
    if (_absent && !(_aged && _agreed)) return;
    setState(() => _busy = true);
    try {
      await _code.use(code, password: password, name: _absent ? name : null);
      // The phone may offer to keep the new password.
      TextInput.finishAutofillContext();
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        switch (refusal.why) {
          case SignInRefusal.accountAbsent:
            _absent = true;
          // Accounts of no kind known here are only told of.
          case SignInRefusal.elsewhere when refusal.accounts.isNotEmpty:
            _elsewhere = refusal.accounts;
          case SignInRefusal.accountExists:
            // One was made since: the same code now sets its password.
            _absent = false;
            _refused = refusal.why;
          case SignInRefusal.codeRejected:
            _codeError = words.codeRejected;
          default:
            _refused = refusal.why;
        }
      });
    }
  }

  Future<void> _sendAgain() async {
    if (_busy || _sending) return;
    setState(() {
      _sending = true;
      _codeError = null;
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
    // Nothing typed here is kept for a sign-in that takes no password.
    _password.clear();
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
  Widget build(BuildContext context) => PopScope(
    canPop: !_busy,
    child: _elsewhere.isEmpty ? _form(context) : _madeElsewhere(context),
  );

  Widget _form(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return AutofillGroup(
      // Leaving with no password set offers nothing to keep.
      onDisposeAction: AutofillContextAction.cancel,
      child: FormPage(
        title: words.forgotPassword,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: CodeMeasures.sentTop),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  widget.email,
                  style: CodeMeasures.address.style(palette.foreground),
                ),
                Semantics(
                  liveRegion: true,
                  child: Text(
                    _again ? words.codeSentAgain : words.codeSent,
                    style: CodeMeasures.sent.style(palette.foreground),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.only(top: CodeMeasures.hintTop),
                  child: Text(
                    words.signUpWithProvider,
                    style: CodeMeasures.hint.style(palette.mutedForeground),
                  ),
                ),
              ],
            ),
          ),
          // The address the new password is kept under.
          Offstage(
            child: ExcludeFocus(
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
          FormInput(
            label: words.codeField,
            controller: _typed,
            hints: const [AutofillHints.oneTimeCode],
            keyboard: TextInputType.number,
            locked: _busy,
            error: _codeError,
            text: CodeMeasures.code,
          ),
          FormInput(
            label: words.newPasswordField,
            controller: _password,
            hints: const [AutofillHints.newPassword],
            secret: true,
            locked: _busy,
            hint: words.passwordHint,
            error: _passwordError,
            action: _absent ? TextInputAction.next : TextInputAction.done,
            onDone: _absent ? null : _use,
          ),
          if (_absent) ..._newAccount(words, palette.foreground),
          if (_refused case final why?)
            FormRefusal(refusalWords(words, why), top: FormMeasures.refusalTop),
          if (_refused == SignInRefusal.passwordUnsure) _toSignIn(words),
          const SizedBox(height: FormMeasures.buttonTop),
          // garam ends every sign-in of an account whose password is reset.
          if (!_absent)
            Padding(
              padding: const EdgeInsets.only(bottom: FormMeasures.noteTop),
              child: Text(
                words.signsOthersOut,
                style: FormMeasures.note.style(palette.mutedForeground),
              ),
            ),
          WideButton(
            label: _absent
                ? (_busy ? words.creating : words.createAccount)
                : (_busy ? words.changing : words.changeAndSignIn),
            primary: true,
            busy: _busy,
            onPressed: _use,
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

  Widget _toSignIn(Words words) => Padding(
    padding: const EdgeInsets.only(top: FormMeasures.linkTop),
    child: Align(
      alignment: Alignment.centerLeft,
      child: FormLink(
        words.backToSignIn,
        onPressed: () =>
            Navigator.of(context).popUntil((route) => route.isFirst),
      ),
    ),
  );

  /// What making the account asks for, as registering does.
  List<Widget> _newAccount(Words words, Color ink) => [
    Padding(
      padding: const EdgeInsets.only(top: CodeMeasures.sayTop),
      child: Semantics(
        liveRegion: true,
        child: Text(words.accountAbsent, style: CodeMeasures.sent.style(ink)),
      ),
    ),
    FormInput(
      label: words.nameField,
      controller: _name,
      hints: const [AutofillHints.name],
      locked: _busy,
      error: _nameError,
      action: TextInputAction.done,
    ),
    const SizedBox(height: RegisterMeasures.ticksTop),
    TickRow(
      height: RegisterMeasures.tickHeight,
      checked: _aged,
      missed: _asked && !_aged,
      onChanged: _busy ? null : (value) => setState(() => _aged = value),
      words: TextSpan(text: words.ageLabel),
      label: words.ageLabel,
    ),
    if (_asked && !_aged) FormRefusal(words.ageRefused, small: true),
    TickRow(
      height: RegisterMeasures.tickHeight,
      checked: _agreed,
      missed: _asked && !_agreed,
      onChanged: _busy ? null : (value) => setState(() => _agreed = value),
      linked: true,
      label: '${words.termsBefore}${words.terms}${words.termsAfter}',
      words: TextSpan(
        children: [
          TextSpan(text: words.termsBefore),
          TextSpan(
            text: words.terms,
            style: const TextStyle(decoration: TextDecoration.underline),
            recognizer: _terms,
          ),
          TextSpan(text: words.termsAfter),
        ],
      ),
    ),
    if (_asked && !_agreed) FormRefusal(words.termsRefused, small: true),
  ];

  Widget _madeElsewhere(BuildContext context) {
    final words = Words.of(context);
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
        Padding(
          padding: const EdgeInsets.only(top: CodeMeasures.sentTop),
          child: Text(
            widget.email,
            style: CodeMeasures.address.style(palette.foreground),
          ),
        ),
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
        if (here.isEmpty) ...[
          _toSignIn(words),
        ] else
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
      ],
    );
  }
}
