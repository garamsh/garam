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
import 'code_screen.dart';
import 'form_input.dart';
import 'form_page.dart';
import 'provider_ways.dart';
import 'refusal_words.dart';
import 'session_port.dart';
import 'tick_row.dart';

// garam's own bounds (ADR-0421 of garam-server), checked before a code or
// a try is spent on them.
const _passwordFloor = 15;
const _passwordCeiling = 128;
const _nameCeiling = 100;
final _username = RegExp(r'^[a-z0-9-]+$');
final _address = RegExp(r'^[!-?A-~]+@[!-?A-~]+$');

enum _Field { name, password, nickname }

/// Making an account: with a provider, or with a password under an
/// address or a username, whichever garam takes. What is typed lives in
/// this screen alone and goes with it.
class RegisterScreen extends StatefulWidget {
  const RegisterScreen({
    super.key,
    required this.session,
    required this.offers,
  });

  final SessionPort session;
  final Offers offers;

  @override
  State<RegisterScreen> createState() => _RegisterScreenState();
}

class _RegisterScreenState extends State<RegisterScreen> {
  final _name = TextEditingController();
  final _password = TextEditingController();
  final _nickname = TextEditingController();
  late final _terms = TapGestureRecognizer()
    ..onTap = () => _read(LegalPage.terms);
  var _errors = const <_Field, String>{};
  var _aged = false;
  var _agreed = false;
  var _asked = false;
  var _hinted = false;
  var _busy = false;
  SignInRefusal? _refused;

  @override
  void dispose() {
    _name.dispose();
    _password.dispose();
    _nickname.dispose();
    _terms.dispose();
    super.dispose();
  }

  bool get _byEmail => widget.offers.email;

  void _read(LegalPage page) => unawaited(
    widget.session.read(
      page,
      korean: Localizations.localeOf(context).languageCode == 'ko',
    ),
  );

  Map<_Field, String> _check(Words words) {
    final name = _name.text.trim();
    final password = _password.text;
    final nickname = _nickname.text.trim();
    return {
      if (_byEmail && !_address.hasMatch(name))
        _Field.name: words.emailRefused
      else if (!_byEmail && !_username.hasMatch(name))
        _Field.name: words.usernameRefused,
      if (password.runes.length < _passwordFloor)
        _Field.password: words.passwordShort
      else if (utf8.encode(password).length > _passwordCeiling)
        _Field.password: words.passwordLong,
      if (_byEmail &&
          (nickname.isEmpty || nickname.runes.length > _nameCeiling))
        _Field.nickname: words.nameRefused,
    };
  }

  Future<void> _create() async {
    if (_busy) return;
    final errors = _check(Words.of(context));
    setState(() {
      _errors = errors;
      _asked = true;
      _refused = null;
    });
    if (errors.isNotEmpty || !_aged || !_agreed) return;
    setState(() => _busy = true);
    // As they stand at the press.
    final name = _name.text.trim();
    final password = _password.text;
    final nickname = _nickname.text.trim();
    try {
      if (_byEmail) {
        final code = await widget.session.mailCode(name);
        if (!mounted) return;
        setState(() => _busy = false);
        await Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => CodeScreen(
              session: widget.session,
              email: name,
              password: password,
              name: nickname,
              code: code,
              ways: widget.offers.ways,
            ),
          ),
        );
      } else {
        await widget.session.register(name, password);
        // The phone may offer to keep the password it was typed into.
        TextInput.finishAutofillContext();
      }
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      setState(() {
        _busy = false;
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
    final refused = await signInWithProvider(
      context,
      widget.session,
      way,
      // Both boxes or neither: the age alone makes no account.
      aged: _aged && _agreed,
    );
    if (!mounted) return;
    setState(() {
      _busy = false;
      _refused = refused;
    });
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final ways = widget.offers.ways;
    return AutofillGroup(
      // Leaving without an account offers nothing to keep.
      onDisposeAction: AutofillContextAction.cancel,
      child: FormPage(
        title: words.createAccount,
        children: [
          if (ways.isNotEmpty) ..._providers(words, ways),
          _input(
            words,
            first: true,
            field: _Field.name,
            label: _byEmail ? words.emailField : words.usernameField,
            controller: _name,
            hints: [
              if (_byEmail) AutofillHints.email else AutofillHints.newUsername,
            ],
            keyboard: _byEmail ? TextInputType.emailAddress : null,
          ),
          _input(
            words,
            field: _Field.password,
            label: words.passwordField,
            controller: _password,
            hints: const [AutofillHints.newPassword],
            secret: true,
            // Stays until it is met: taking it away on leaving the field
            // would move what is pressed.
            hint: _hinted && _password.text.runes.length < _passwordFloor
                ? words.passwordHint
                : null,
            onFocus: () => setState(() => _hinted = true),
          ),
          if (_byEmail)
            _input(
              words,
              field: _Field.nickname,
              label: words.nameField,
              controller: _nickname,
              hints: const [AutofillHints.name],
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
          if (_asked && !_aged) _tickRefusal(words.ageRefused),
          TickRow(
            height: RegisterMeasures.tickHeight,
            checked: _agreed,
            missed: _asked && !_agreed,
            onChanged: _busy
                ? null
                : (value) => setState(() => _agreed = value),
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
          if (_asked && !_agreed) _tickRefusal(words.termsRefused),
          if (_refused case final why?)
            FormRefusal(refusalWords(words, why), top: FormMeasures.refusalTop),
          SizedBox(
            height:
                RegisterMeasures.buttonTop -
                (_asked && !_agreed ? RegisterMeasures.tickRefusalLift : 0),
          ),
          WideButton(
            label: _busy
                ? (_byEmail ? words.sendingCode : words.creating)
                : words.createAccount,
            height: RegisterMeasures.buttonHeight,
            primary: true,
            busy: _busy,
            onPressed: _create,
          ),
          const SizedBox(height: RegisterMeasures.againTop),
          FormAside(
            question: words.haveAccount,
            answer: words.signIn,
            // Signing in is the first screen's: every way is there.
            onPressed: () =>
                Navigator.of(context).popUntil((route) => route.isFirst),
          ),
          // Read, never agreed to, so it is apart from the boxes.
          Center(
            child: Semantics(
              container: true,
              link: true,
              child: InkWell(
                onTap: () => _read(LegalPage.privacy),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(
                    minHeight: StartMeasures.legalHeight,
                  ),
                  child: Padding(
                    padding: const EdgeInsets.only(
                      bottom: RegisterMeasures.privacyUnder,
                    ),
                    child: Center(
                      widthFactor: 1,
                      heightFactor: 1,
                      child: Text(
                        words.privacyPolicy,
                        style: StartMeasures.legal.style(
                          palette.mutedForeground,
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  List<Widget> _providers(Words words, Set<SignInWith> ways) {
    final palette = paletteOf(context);
    final apple = ways.contains(SignInWith.apple);
    return [
      SizedBox(
        height: apple
            ? RegisterMeasures.appleProvidersTop
            : RegisterMeasures.providersTop,
      ),
      if (apple)
        AppleButton(
          continues: true,
          busy: _busy,
          onPressed: () => _provider(SignInWith.apple),
        ),
      if (apple && ways.contains(SignInWith.google))
        const SizedBox(height: StartMeasures.appleButtonGap),
      if (ways.contains(SignInWith.google))
        GoogleButton(
          label: words.continueGoogle,
          beside: apple,
          busy: _busy,
          onPressed: () => _provider(SignInWith.google),
        ),
      Padding(
        padding: const EdgeInsets.only(top: RegisterMeasures.orTop),
        child: Row(
          spacing: RegisterMeasures.orGap,
          children: [
            Expanded(child: Divider(height: 1, color: palette.border)),
            Text(
              words.orDivider,
              style: RegisterMeasures.or.style(palette.mutedForeground),
            ),
            Expanded(child: Divider(height: 1, color: palette.border)),
          ],
        ),
      ),
    ];
  }

  Widget _input(
    Words words, {
    required _Field field,
    required String label,
    required TextEditingController controller,
    required List<String> hints,
    TextInputType? keyboard,
    bool secret = false,
    bool first = false,
    String? hint,
    VoidCallback? onFocus,
  }) {
    final last = field == (_byEmail ? _Field.nickname : _Field.password);
    return FormInput(
      key: ValueKey(field),
      label: label,
      controller: controller,
      hints: hints,
      keyboard: keyboard,
      secret: secret,
      locked: _busy,
      hint: hint,
      error: _errors[field],
      onFocus: onFocus,
      action: last ? TextInputAction.done : TextInputAction.next,
      top: first && widget.offers.ways.isNotEmpty
          ? RegisterMeasures.firstFieldTop
          : RegisterMeasures.fieldTop,
      labelGap: RegisterMeasures.labelGap,
      height: RegisterMeasures.fieldHeight,
      noteTop: RegisterMeasures.noteTop,
    );
  }

  Widget _tickRefusal(String words) => Transform.translate(
    offset: const Offset(0, -RegisterMeasures.tickRefusalLift),
    child: FormRefusal(words, small: true),
  );
}
