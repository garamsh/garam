import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:intl/intl.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/type.dart';
import '../l10n/app_localizations.dart';
import 'task_sheets.dart';
import 'tasks_port.dart';

// What garam holds a task to (ADR-0475), counted in characters.
const _longestTitle = 100;
const _longestText = 8000;
const _longestQuestion = 200;
const _mostButtons = 6;
const _mostLinks = 20;

final _random = Random.secure();

/// A random UUID, version 4.
String _newId() {
  final bytes = List.generate(16, (_) => _random.nextInt(256));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  final hex = [for (final byte in bytes) byte.toRadixString(16).padLeft(2, '0')]
      .join();
  return '${hex.substring(0, 8)}-${hex.substring(8, 12)}-'
      '${hex.substring(12, 16)}-${hex.substring(16, 20)}-${hex.substring(20)}';
}

/// A new task of an organization. Only its title and whom it is for are
/// asked for.
class NewTaskScreen extends StatefulWidget {
  const NewTaskScreen({
    super.key,
    required this.tasks,
    required this.orgs,
    required this.now,
  }) : assert(orgs.length > 0);

  final TasksPort tasks;

  /// The person's organizations, the one first offered first.
  final List<TaskOrg> orgs;
  final DateTime Function() now;

  @override
  State<NewTaskScreen> createState() => _NewTaskScreenState();
}

class _NewTaskScreenState extends State<NewTaskScreen> {
  final _title = TextEditingController();
  final _text = TextEditingController();
  final _textFocus = FocusNode();
  late TaskOrg _org = widget.orgs.first;
  late Future<TaskChoices> _choices = _read();
  TaskAssignee? _assignee;
  DateTime? _due;
  final _documents = <TaskDocument>[];
  final _buttons = <String>[];
  String? _problem;
  var _sending = false;

  /// Kept while what is sent stays the same, so that sending it again
  /// makes no second task.
  String? _id;

  @override
  void dispose() {
    _title.dispose();
    _text.dispose();
    _textFocus.dispose();
    super.dispose();
  }

  Future<TaskChoices> _read() async {
    final org = _org.slug;
    final choices = await widget.tasks.choices(org);
    // Another organization may have been chosen since.
    if (mounted && org == _org.slug) {
      setState(() {
        _assignee = choices.assignees.where((a) => a.me).firstOrNull;
      });
    }
    return choices;
  }

  void _changed([VoidCallback? change]) => setState(() {
    change?.call();
    _id = null;
    _problem = null;
  });

  String? _wrong(Words words) {
    final text = _text.text.trim();
    if (_title.text.trim().runes.length > _longestTitle) {
      return words.taskTitleLong;
    }
    if (_buttons.isEmpty) {
      return text.runes.length > _longestText ? words.taskTextLong : null;
    }
    if (_assignee!.me) return words.taskAskSelf;
    if (text.isEmpty) return words.taskQuestionEmpty;
    return text.runes.length > _longestQuestion ? words.taskQuestionLong : null;
  }

  Future<void> _make() async {
    final words = Words.of(context);
    final wrong = _wrong(words);
    if (wrong != null) return setState(() => _problem = wrong);
    setState(() {
      _sending = true;
      _problem = null;
    });
    final task = NewTask(
      id: _id ??= _newId(),
      title: _title.text.trim(),
      assignee: _assignee!.ref,
      text: _text.text.trim(),
      due: _due,
      links: [for (final document in _documents) document.link],
      buttons: [for (final label in _buttons) TaskButton(label)],
    );
    try {
      await widget.tasks.create(_org.slug, task);
      if (mounted) Navigator.of(context).pop();
      return;
    } on TaskUnsure {
      _problem = words.taskUnsure;
    } on TaskRefused catch (refused) {
      _problem = refused.notHere ? words.notHereYet : words.taskNotMade;
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      _problem = words.taskNotMade;
    }
    if (mounted) setState(() => _sending = false);
  }

  Future<void> _pickOrg() async {
    final org = await chooseOrg(context, widget.orgs, _org);
    if (org == null || org.slug == _org.slug || !mounted) return;
    // Who and what belong to the organization that was left.
    _changed(() {
      _org = org;
      _assignee = null;
      _documents.clear();
      _choices = _read();
    });
  }

  Future<void> _pickAssignee(TaskChoices choices) async {
    final assignee = await chooseAssignee(
      context,
      choices.assignees,
      _assignee,
    );
    if (assignee != null && mounted) _changed(() => _assignee = assignee);
  }

  Future<void> _pickDue() async {
    final due = await chooseDay(context, today: widget.now(), chosen: _due);
    if (due != null && mounted) _changed(() => _due = due);
  }

  Future<void> _pickDocument(TaskChoices choices) async {
    final document = await chooseDocument(context, choices.documents, {
      for (final document in _documents) document.link,
    }, full: _documents.length >= _mostLinks);
    if (document == null || !mounted) return;
    _changed(() {
      final before = _documents.length;
      _documents.removeWhere((d) => d.link == document.link);
      if (_documents.length == before) _documents.add(document);
    });
  }

  Future<void> _addButton() async {
    final label = await writeButton(context, _buttons.toSet());
    if (label != null && mounted) _changed(() => _buttons.add(label));
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final ready =
        !_sending && _assignee != null && _title.text.trim().isNotEmpty;
    return Scaffold(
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
                            hint: words.taskTitle,
                            style: NewTaskMeasures.title,
                            padding: const EdgeInsets.fromLTRB(
                              NewTaskMeasures.side,
                              NewTaskMeasures.titleTop,
                              NewTaskMeasures.side,
                              0,
                            ),
                            autofocus: true,
                            oneLine: true,
                          ),
                          _field(
                            _text,
                            hint: words.taskText,
                            style: NewTaskMeasures.text,
                            padding: const EdgeInsets.fromLTRB(
                              NewTaskMeasures.side,
                              NewTaskMeasures.textGap,
                              NewTaskMeasures.side,
                              NewTaskMeasures.textGap,
                            ),
                            focus: _textFocus,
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
                          FutureBuilder<TaskChoices>(
                            future: _choices,
                            builder: (context, snapshot) => _chips(
                              snapshot.connectionState == ConnectionState.done
                                  ? snapshot.data
                                  : null,
                              unread: snapshot.hasError,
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
            onPressed: () => Navigator.of(context).pop(),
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
            onPressed: ready ? _make : null,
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
            child: Text(words.taskMake),
          ),
        ],
      ),
    );
  }

  Widget _field(
    TextEditingController controller, {
    required String hint,
    required TextSpec style,
    required EdgeInsets padding,
    FocusNode? focus,
    bool autofocus = false,
    bool oneLine = false,
  }) {
    final palette = paletteOf(context);
    return TextField(
      controller: controller,
      focusNode: focus,
      autofocus: autofocus,
      maxLines: null,
      onChanged: (_) => _changed(),
      textInputAction: oneLine ? TextInputAction.next : null,
      inputFormatters: [if (oneLine) FilteringTextInputFormatter.deny('\n')],
      style: style.style(palette.foreground),
      decoration: InputDecoration(
        hintText: hint,
        hintStyle: style.style(palette.mutedForeground),
        border: InputBorder.none,
        isCollapsed: true,
        contentPadding: padding,
      ),
    );
  }

  /// What is attached, then what can be set.
  Widget _chips(TaskChoices? choices, {required bool unread}) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final assignee = _assignee;
    final due = switch (_due) {
      final due? => DateFormat.MMMd(words.localeName).format(due),
      null => null,
    };
    Widget icon(LineIcon icon) => Line(
      icon,
      size: NewTaskMeasures.chipIcon,
      color: palette.mutedForeground,
    );
    Widget row(List<Widget> chips) => Padding(
      padding: const EdgeInsets.fromLTRB(
        NewTaskMeasures.side,
        0,
        NewTaskMeasures.side,
        NewTaskMeasures.rowsBottom,
      ),
      child: Wrap(
        spacing: NewTaskMeasures.chipGap,
        runSpacing: NewTaskMeasures.chipGap,
        children: chips,
      ),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (unread)
          row([
            Text(
              words.taskChoicesUnread,
              style: NewTaskMeasures.unset.style(palette.mutedForeground),
            ),
            _Chip(
              label: words.retry,
              onTap: () => _changed(() => _choices = _read()),
            ),
          ]),
        if (_documents.isNotEmpty || _buttons.isNotEmpty)
          row([
            for (final document in _documents)
              _Chip(
                key: ValueKey(document.link),
                leading: icon(LineIcon.document),
                label: document.title,
                filled: true,
                onClear: () => _changed(() => _documents.remove(document)),
              ),
            for (final label in _buttons)
              _Chip(
                key: ValueKey(label),
                label: label,
                chosen: true,
                onClear: () => _changed(() => _buttons.remove(label)),
              ),
          ]),
        row([
          _Chip(
            leading: OrgMark(_org.name, size: NewTaskMeasures.orgMark),
            label: _org.name,
            hint: words.taskOrg,
            chosen: true,
            opens: true,
            onTap: _pickOrg,
          ),
          _Chip(
            leading: assignee == null
                ? null
                : TaskFace(assignee.person, size: NewTaskMeasures.chipFace),
            label: assignee?.person.name ?? words.taskAssignee,
            hint: words.taskAssignee,
            chosen: assignee != null,
            opens: true,
            onTap: choices == null ? null : () => _pickAssignee(choices),
          ),
          _Chip(
            leading: icon(LineIcon.calendar),
            label: due ?? words.taskDue,
            hint: words.taskDue,
            chosen: due != null,
            onTap: _pickDue,
            onClear: due == null ? null : () => _changed(() => _due = null),
          ),
          _Chip(
            leading: icon(LineIcon.paperclip),
            label: words.taskDocument,
            onTap: choices == null ? null : () => _pickDocument(choices),
          ),
          if (_buttons.length < _mostButtons)
            _Chip(
              leading: icon(LineIcon.plus),
              label: words.taskAnswerButton,
              onTap: _addButton,
            ),
        ]),
      ],
    );
  }
}

class _Chip extends StatelessWidget {
  const _Chip({
    super.key,
    required this.label,
    this.leading,
    this.hint,
    this.chosen = false,
    this.filled = false,
    this.opens = false,
    this.onTap,
    this.onClear,
  });

  final String label;
  final Widget? leading;

  /// What the chip sets, said after its label.
  final String? hint;

  /// Whether something is set, and drawn as such.
  final bool chosen;
  final bool filled;

  /// Whether a mark says a list follows.
  final bool opens;
  final VoidCallback? onTap;
  final VoidCallback? onClear;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final clear = onClear;
    final style = (chosen ? NewTaskMeasures.chosen : NewTaskMeasures.unset)
        .style(chosen || filled ? palette.foreground : muted);
    final body = Padding(
      padding: EdgeInsets.only(
        left: NewTaskMeasures.chipSide,
        right: clear == null ? NewTaskMeasures.chipSide : 0,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: NewTaskMeasures.chipInner,
        children: [
          if (leading case final leading?) ExcludeSemantics(child: leading),
          Flexible(
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: style,
            ),
          ),
          if (opens)
            Line(
              LineIcon.chevronDown,
              size: NewTaskMeasures.chipIcon,
              color: muted,
            ),
        ],
      ),
    );
    return Material(
      color: filled ? palette.muted : Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(NewTaskMeasures.chipRadius),
        side: BorderSide(color: filled ? Colors.transparent : palette.border),
      ),
      clipBehavior: Clip.antiAlias,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: NewTaskMeasures.chip),
        child: IntrinsicHeight(
          child: Row(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Flexible(
                child: MergeSemantics(
                  child: Semantics(
                    button: onTap != null,
                    hint: hint,
                    child: InkWell(onTap: onTap, child: body),
                  ),
                ),
              ),
              if (clear != null)
                Semantics(
                  button: true,
                  label: words.removeNamed(label),
                  excludeSemantics: true,
                  onTap: clear,
                  child: InkWell(
                    onTap: clear,
                    child: Padding(
                      padding: const EdgeInsets.only(
                        left: NewTaskMeasures.chipInner,
                        right: NewTaskMeasures.chipSide,
                      ),
                      child: Center(
                        widthFactor: 1,
                        child: Line(
                          LineIcon.close,
                          size: NewTaskMeasures.chipIcon,
                          color: muted,
                        ),
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
