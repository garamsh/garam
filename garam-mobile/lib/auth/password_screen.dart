import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../design/back_arrow.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'refusal_words.dart';
import 'session_port.dart';

/// Signing in with a password. What is typed lives in this screen alone
/// and goes with it.
class PasswordScreen extends StatefulWidget {
  const PasswordScreen({super.key, required this.session});

  final SessionPort session;

  @override
  State<PasswordScreen> createState() => _PasswordScreenState();
}

class _PasswordScreenState extends State<PasswordScreen> {
  /// A password shown is hidden again once the app is not in front, and
  /// so is not in the picture the system keeps of it.
  late final AppLifecycleListener _life;
  final _name = TextEditingController();
  final _password = TextEditingController();
  var _shown = false;
  var _busy = false;
  SignInRefusal? _refused;

  @override
  void initState() {
    super.initState();
    _life = AppLifecycleListener(
      onInactive: () => setState(() => _shown = false),
    );
  }

  @override
  void dispose() {
    _life.dispose();
    _name.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _signIn() async {
    final name = _name.text.trim();
    final password = _password.text;
    if (_busy || name.isEmpty || password.isEmpty) return;
    setState(() {
      _busy = true;
      _refused = null;
    });
    try {
      await widget.session.signIn(name, password);
      // The phone may offer to keep the password it was typed into.
      TextInput.finishAutofillContext();
    } on SignInRefused catch (refusal) {
      if (!mounted) return;
      _password.clear();
      setState(() {
        _busy = false;
        _refused = refusal.why;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const SizedBox(
              height: ChatHeaderMeasures.minHeight,
              child: Padding(
                padding: EdgeInsets.only(left: ChatHeaderMeasures.start),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: BackArrow(),
                ),
              ),
            ),
            Expanded(
              child: AutofillGroup(
                // Leaving without signing in offers nothing to keep.
                onDisposeAction: AutofillContextAction.cancel,
                child: ListView(
                  padding: const EdgeInsets.fromLTRB(
                    FormMeasures.side,
                    FormMeasures.top,
                    FormMeasures.side,
                    FormMeasures.side,
                  ),
                  children: [
                    Semantics(
                      header: true,
                      child: Text(
                        words.signInTitle,
                        style: FormMeasures.title.style(palette.foreground),
                      ),
                    ),
                    _Field(
                      label: words.userField,
                      controller: _name,
                      hints: const [
                        AutofillHints.username,
                        AutofillHints.email,
                      ],
                      keyboard: TextInputType.emailAddress,
                      action: TextInputAction.next,
                    ),
                    _Field(
                      label: words.passwordField,
                      controller: _password,
                      hints: const [AutofillHints.password],
                      hidden: !_shown,
                      action: TextInputAction.done,
                      onDone: _signIn,
                      trailing: Semantics(
                        container: true,
                        button: true,
                        label: _shown ? words.hidePassword : words.showPassword,
                        child: InkResponse(
                          onTap: () => setState(() => _shown = !_shown),
                          child: SizedBox.square(
                            dimension: FormMeasures.reveal,
                            child: Center(
                              child: Line(
                                _shown ? LineIcon.eyeOff : LineIcon.eye,
                                size: ChatHeaderMeasures.icon,
                                color: palette.mutedForeground,
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                    if (_refused case final why?)
                      Padding(
                        padding: const EdgeInsets.only(
                          top: FormMeasures.refusalTop,
                        ),
                        child: Semantics(
                          liveRegion: true,
                          child: Text(
                            refusalWords(words, why),
                            style: FormMeasures.refusal.style(palette.danger),
                          ),
                        ),
                      ),
                    SizedBox(
                      height: _refused == null
                          ? FormMeasures.buttonTop
                          : FormMeasures.refusedButtonTop,
                    ),
                    WideButton(
                      label: _busy ? words.signingIn : words.signIn,
                      primary: true,
                      busy: _busy,
                      onPressed: _signIn,
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Field extends StatelessWidget {
  const _Field({
    required this.label,
    required this.controller,
    required this.hints,
    required this.action,
    this.keyboard,
    this.hidden = false,
    this.onDone,
    this.trailing,
  });

  final String label;
  final TextEditingController controller;
  final List<String> hints;
  final TextInputAction action;
  final TextInputType? keyboard;
  final bool hidden;
  final VoidCallback? onDone;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Padding(
      padding: const EdgeInsets.only(top: FormMeasures.fieldTop),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: FormMeasures.labelGap,
        children: [
          ExcludeSemantics(
            child: Text(
              label,
              style: FormMeasures.label.style(palette.foreground),
            ),
          ),
          Container(
            constraints: const BoxConstraints(
              minHeight: FormMeasures.fieldHeight,
            ),
            padding: const EdgeInsets.only(
              left: FormMeasures.fieldStart,
              right: FormMeasures.fieldEnd,
            ),
            decoration: BoxDecoration(
              border: Border.all(color: palette.input),
              borderRadius: BorderRadius.circular(ButtonMeasures.tallRadius),
            ),
            child: Row(
              children: [
                Expanded(
                  child: Semantics(
                    label: label,
                    child: TextField(
                      controller: controller,
                      autofillHints: hints,
                      keyboardType: keyboard,
                      textInputAction: action,
                      obscureText: hidden,
                      autocorrect: false,
                      enableSuggestions: false,
                      onSubmitted: onDone == null ? null : (_) => onDone!(),
                      style: FormMeasures.input.style(palette.foreground),
                      decoration: const InputDecoration.collapsed(
                        hintText: null,
                      ),
                    ),
                  ),
                ),
                ?trailing,
              ],
            ),
          ),
        ],
      ),
    );
  }
}
