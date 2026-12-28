import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/type.dart';
import '../l10n/app_localizations.dart';
import 'form_page.dart';

/// A labelled field with what is said under it. A [secret] one is hidden
/// until the eye is pressed.
class FormInput extends StatefulWidget {
  const FormInput({
    super.key,
    required this.label,
    required this.controller,
    this.hints = const [],
    this.action = TextInputAction.next,
    this.keyboard,
    this.secret = false,
    this.onDone,
    this.onFocus,
    this.hint,
    this.error,
    this.top = FormMeasures.fieldTop,
    this.labelGap = FormMeasures.labelGap,
    this.height = FormMeasures.fieldHeight,
    this.noteTop = FormMeasures.noteTop,
    this.text = FormMeasures.input,
    this.locked = false,
  });

  final String label;
  final TextEditingController controller;
  final List<String> hints;
  final TextInputAction action;
  final TextInputType? keyboard;
  final bool secret;
  final VoidCallback? onDone;
  final VoidCallback? onFocus;

  /// What the field asks for, where [error] says nothing.
  final String? hint;
  final String? error;

  final double top;
  final double labelGap;
  final double height;
  final double noteTop;
  final TextSpec text;

  /// Takes no typing, while what is in it is being sent.
  final bool locked;

  @override
  State<FormInput> createState() => _FormInputState();
}

class _FormInputState extends State<FormInput> {
  var _shown = false;
  late final AppLifecycleListener _life;

  @override
  void initState() {
    super.initState();
    // What is shown is hidden before the system takes its picture of the app.
    _life = AppLifecycleListener(
      onInactive: () => setState(() => _shown = false),
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    // And once another screen lies over this one.
    if (ModalRoute.isCurrentOf(context) == false) _shown = false;
  }

  @override
  void dispose() {
    _life.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Padding(
      padding: EdgeInsets.only(top: widget.top),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ExcludeSemantics(
            child: Text(
              widget.label,
              style: FormMeasures.label.style(palette.foreground),
            ),
          ),
          SizedBox(height: widget.labelGap),
          Container(
            constraints: BoxConstraints(minHeight: widget.height),
            padding: const EdgeInsets.only(
              left: FormMeasures.fieldStart,
              right: FormMeasures.fieldEnd,
            ),
            decoration: BoxDecoration(
              border: Border.all(
                color: widget.error == null ? palette.input : palette.danger,
              ),
              borderRadius: BorderRadius.circular(ButtonMeasures.tallRadius),
            ),
            child: Row(
              children: [
                Expanded(
                  child: Semantics(
                    label: widget.label,
                    child: Focus(
                      canRequestFocus: false,
                      skipTraversal: true,
                      onFocusChange: (focused) {
                        if (focused) widget.onFocus?.call();
                      },
                      child: TextField(
                        controller: widget.controller,
                        readOnly: widget.locked,
                        autofillHints: widget.hints,
                        keyboardType: widget.keyboard,
                        textInputAction: widget.action,
                        obscureText: widget.secret && !_shown,
                        autocorrect: false,
                        enableSuggestions: false,
                        // A password shown is not one to learn.
                        enableIMEPersonalizedLearning: !widget.secret,
                        onSubmitted: widget.onDone == null
                            ? null
                            : (_) => widget.onDone!(),
                        style: widget.text.style(palette.foreground),
                        decoration: const InputDecoration.collapsed(
                          hintText: null,
                        ),
                      ),
                    ),
                  ),
                ),
                if (widget.secret)
                  Semantics(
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
              ],
            ),
          ),
          if (widget.error case final error?)
            FormRefusal(error, top: widget.noteTop, small: true)
          else if (widget.hint case final hint?)
            Padding(
              padding: EdgeInsets.only(top: widget.noteTop),
              child: Text(
                hint,
                style: FormMeasures.note.style(palette.mutedForeground),
              ),
            ),
        ],
      ),
    );
  }
}
