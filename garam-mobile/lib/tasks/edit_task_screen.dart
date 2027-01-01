import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/type.dart';
import '../l10n/app_localizations.dart';
import 'task_sheet_rows.dart';

// What garam holds a task to (ADR-0475), counted in characters.
const _longestTitle = 100;
const _longestText = 8000;

/// A task's title and text, written over. It closes once [save] takes
/// them, and keeps the words where it does not.
class EditTaskScreen extends StatefulWidget {
  const EditTaskScreen({
    super.key,
    required this.title,
    required this.text,
    required this.save,
  });

  final String title, text;

  /// Saves what changed, each null where it did not.
  final Future<ChangeEnd> Function(String? title, String? text) save;

  @override
  State<EditTaskScreen> createState() => _EditTaskScreenState();
}

class _EditTaskScreenState extends State<EditTaskScreen> {
  late final _title = TextEditingController(text: widget.title);
  late final _text = TextEditingController(text: widget.text);
  final _textFocus = FocusNode();
  String? _problem;
  var _sending = false;

  String? get _newTitle {
    final title = _title.text.trim();
    return title == widget.title ? null : title;
  }

  String? get _newText {
    final text = _text.text.trim();
    return text == widget.text.trim() ? null : text;
  }

  bool get _changed => _newTitle != null || _newText != null;

  @override
  void dispose() {
    _title.dispose();
    _text.dispose();
    _textFocus.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final words = Words.of(context);
    final wrong = _title.text.trim().runes.length > _longestTitle
        ? words.taskTitleLong
        : _text.text.trim().runes.length > _longestText
        ? words.taskTextLong
        : null;
    if (wrong != null) return setState(() => _problem = wrong);
    setState(() {
      _sending = true;
      _problem = null;
    });
    final end = await widget.save(_newTitle, _newText);
    if (!mounted) return;
    if (end is ChangeDone) return Navigator.of(context).pop();
    setState(() {
      _sending = false;
      if (end case ChangeFailed(:final problem)) _problem = problem;
    });
  }

  Future<void> _close() async {
    if (_sending) return;
    final words = Words.of(context);
    final navigator = Navigator.of(context);
    if (!_changed ||
        await askSure(
          context,
          title: words.editDiscardAsk,
          about: words.editDiscardAbout,
          no: words.editKeep,
          yes: words.editDiscard,
        )) {
      navigator.pop();
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final ready = !_sending && _changed && _title.text.trim().isNotEmpty;
    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (popped, _) {
        if (!popped) _close();
      },
      child: Scaffold(
        body: SafeArea(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _bar(ready),
              Expanded(
                child: AbsorbPointer(
                  absorbing: _sending,
                  child: CustomScrollView(
                    slivers: [
                      SliverFillRemaining(
                        hasScrollBody: false,
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            _field(
                              _title,
                              label: words.taskTitle,
                              style: NewTaskMeasures.title,
                              padding: const EdgeInsets.fromLTRB(
                                NewTaskMeasures.side,
                                NewTaskMeasures.titleTop,
                                NewTaskMeasures.side,
                                0,
                              ),
                              oneLine: true,
                            ),
                            _field(
                              _text,
                              label: words.taskText,
                              style: NewTaskMeasures.text,
                              padding: const EdgeInsets.fromLTRB(
                                NewTaskMeasures.side,
                                NewTaskMeasures.textGap,
                                NewTaskMeasures.side,
                                NewTaskMeasures.textGap,
                              ),
                              focus: _textFocus,
                              autofocus: true,
                            ),
                            // The room under the words writes in them too.
                            Expanded(
                              child: GestureDetector(
                                behavior: HitTestBehavior.opaque,
                                excludeFromSemantics: true,
                                onTap: _textFocus.requestFocus,
                              ),
                            ),
                            if (_problem case final problem?)
                              Padding(
                                padding: const EdgeInsets.fromLTRB(
                                  NewTaskMeasures.side,
                                  0,
                                  NewTaskMeasures.side,
                                  NewTaskMeasures.rowsBottom,
                                ),
                                child: Semantics(
                                  liveRegion: true,
                                  child: Text(
                                    problem,
                                    style: NewTaskMeasures.unset.style(
                                      palette.danger,
                                    ),
                                  ),
                                ),
                              ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _bar(bool ready) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Container(
      constraints: const BoxConstraints(minHeight: NewTaskMeasures.bar),
      padding: const EdgeInsets.only(
        left: NewTaskMeasures.closeStart,
        right: NewTaskMeasures.side,
      ),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          IconButton(
            onPressed: _close,
            tooltip: words.close,
            constraints: const BoxConstraints.tightFor(
              width: NewTaskMeasures.closeSize,
              height: NewTaskMeasures.closeSize,
            ),
            icon: Line(
              LineIcon.close,
              size: NewTaskMeasures.closeIcon,
              stroke: NewTaskMeasures.closeStroke,
              color: palette.mutedForeground,
            ),
          ),
          FilledButton(
            onPressed: ready ? _save : null,
            style: FilledButton.styleFrom(
              backgroundColor: palette.primary,
              foregroundColor: palette.primaryForeground,
              disabledBackgroundColor: palette.muted,
              disabledForegroundColor: palette.mutedForeground,
              minimumSize: const Size(0, NewTaskMeasures.make),
              tapTargetSize: MaterialTapTargetSize.padded,
              padding: const EdgeInsets.symmetric(
                horizontal: NewTaskMeasures.makeSide,
              ),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(NewTaskMeasures.chipRadius),
              ),
              textStyle: NewTaskMeasures.makeLabel.style(
                palette.primaryForeground,
              ),
            ),
            child: Text(words.taskSave),
          ),
        ],
      ),
    );
  }

  Widget _field(
    TextEditingController controller, {
    required String label,
    required TextSpec style,
    required EdgeInsets padding,
    FocusNode? focus,
    bool autofocus = false,
    bool oneLine = false,
  }) {
    final palette = paletteOf(context);
    return Semantics(
      label: label,
      child: TextField(
        controller: controller,
        focusNode: focus,
        autofocus: autofocus,
        maxLines: null,
        onChanged: (_) => setState(() => _problem = null),
        textInputAction: oneLine ? TextInputAction.next : null,
        inputFormatters: [if (oneLine) FilteringTextInputFormatter.deny('\n')],
        style: style.style(palette.foreground),
        decoration: InputDecoration(
          hintText: label,
          hintStyle: style.style(palette.mutedForeground),
          border: InputBorder.none,
          isCollapsed: true,
          contentPadding: padding,
        ),
      ),
    );
  }
}
