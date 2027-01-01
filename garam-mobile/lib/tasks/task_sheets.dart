import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:intl/intl.dart';

import '../design/bot_avatar.dart';
import '../design/choice_buttons.dart';
import '../design/icons.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/notice.dart';
import '../design/theme.dart';
import '../devices/sheet.dart';
import '../l10n/app_localizations.dart';
import 'tasks_port.dart';

const _longestLabel = 40;

/// A sheet of the new task screen, kept above the keyboard.
Future<T?> _sheet<T>(BuildContext context, Widget child) => showSheet<T>(
  context,
  radius: NewTaskMeasures.sheetRadius,
  (context) => Padding(
    padding: EdgeInsets.only(
      top: NewTaskMeasures.sheetTop,
      bottom:
          MediaQuery.viewInsetsOf(context).bottom +
          MediaQuery.paddingOf(context).bottom,
    ),
    child: child,
  ),
);

/// The face of someone a task goes to.
class TaskFace extends StatelessWidget {
  const TaskFace(this.person, {super.key, required this.size});

  final TaskPerson person;
  final double size;

  @override
  Widget build(BuildContext context) => switch (person.look) {
    final look? => BotAvatar(
      look: look,
      state: null,
      size: size,
      headOnly: true,
    ),
    null => InitialAvatar(person.name, size: size),
  };
}

/// The square an organization is marked with.
class OrgMark extends StatelessWidget {
  const OrgMark(this.name, {super.key, required this.size});

  final String name;
  final double size;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final scale = size / NewTaskMeasures.orgMark;
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: palette.foreground.withValues(
            alpha: NewTaskMeasures.orgMarkTint,
          ),
          borderRadius: BorderRadius.circular(
            NewTaskMeasures.orgMarkRadius * scale,
          ),
        ),
        child: Text(
          name.characters.first,
          textScaler: TextScaler.noScaling,
          style: NewTaskMeasures.orgInitial
              .style(palette.foreground)
              .copyWith(fontSize: NewTaskMeasures.orgInitial.size * scale),
        ),
      ),
    );
  }
}

/// One choice of a sheet, or of a list that is checked off.
class SheetOption extends StatelessWidget {
  const SheetOption({
    super.key,
    this.leading,
    required this.name,
    required this.chosen,
    required this.onTap,
    this.aside,
    this.side = NewTaskMeasures.optionSide,
    this.whole = false,
  });

  final Widget? leading;

  /// What it holds off the edges itself; none on a screen that already
  /// does.
  final double side;

  /// Every word shows, on as many lines as it takes.
  final bool whole;
  final String name;
  final String? aside;
  final bool chosen;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return MergeSemantics(
      child: Semantics(
        button: true,
        selected: chosen,
        child: InkWell(
          onTap: onTap,
          child: ConstrainedBox(
            constraints: const BoxConstraints(
              minHeight: NewTaskMeasures.option,
            ),
            child: Padding(
              padding: EdgeInsets.symmetric(horizontal: side),
              child: Row(
                spacing: NewTaskMeasures.optionGap,
                children: [
                  ?leading,
                  Expanded(
                    child: Text.rich(
                      TextSpan(
                        text: name,
                        children: [
                          if (aside case final aside?)
                            TextSpan(
                              text: '   $aside',
                              style: TextStyle(color: palette.mutedForeground),
                            ),
                        ],
                      ),
                      maxLines: whole ? null : 1,
                      overflow: whole ? null : TextOverflow.ellipsis,
                      style: NewTaskMeasures.name.style(
                        onTap == null
                            ? palette.mutedForeground
                            : palette.foreground,
                      ),
                    ),
                  ),
                  if (chosen)
                    Line(
                      LineIcon.check,
                      size: NewTaskMeasures.optionIcon,
                      color: palette.foreground,
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// A list a sheet holds, no taller than the screen leaves it.
Widget _options(int count, IndexedWidgetBuilder builder) => Flexible(
  child: ListView.builder(
    shrinkWrap: true,
    padding: EdgeInsets.zero,
    itemCount: count,
    itemBuilder: builder,
  ),
);

Future<TaskOrg?> chooseOrg(
  BuildContext context,
  List<TaskOrg> orgs,
  TaskOrg chosen,
) => _sheet(
  context,
  Builder(
    builder: (context) => Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        _options(
          orgs.length,
          (_, index) => SheetOption(
            leading: OrgMark(
              orgs[index].name,
              size: NewTaskMeasures.optionFace,
            ),
            name: orgs[index].name,
            chosen: orgs[index].slug == chosen.slug,
            onTap: () => Navigator.of(context).pop(orgs[index]),
          ),
        ),
      ],
    ),
  ),
);

Future<TaskAssignee?> chooseAssignee(
  BuildContext context,
  List<TaskAssignee> assignees,
  TaskAssignee? chosen,
) => _sheet(context, _Assignees(assignees, chosen));

class _Assignees extends StatefulWidget {
  const _Assignees(this.assignees, this.chosen);

  final List<TaskAssignee> assignees;
  final TaskAssignee? chosen;

  @override
  State<_Assignees> createState() => _AssigneesState();
}

class _AssigneesState extends State<_Assignees> {
  var _sought = '';

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final sought = _sought.trim().toLowerCase();
    final found = [
      for (final assignee in widget.assignees)
        if (assignee.person.name.toLowerCase().contains(sought)) assignee,
    ];
    final edge = OutlineInputBorder(
      borderRadius: BorderRadius.circular(NewTaskMeasures.chipRadius),
      borderSide: BorderSide(color: palette.input),
    );
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(
            NewTaskMeasures.optionSide,
            NewTaskMeasures.searchTop,
            NewTaskMeasures.optionSide,
            NewTaskMeasures.searchBottom,
          ),
          child: TextField(
            onChanged: (sought) => setState(() => _sought = sought),
            style: NewTaskMeasures.name.style(palette.foreground),
            decoration: InputDecoration(
              hintText: words.taskFind,
              hintStyle: NewTaskMeasures.name.style(palette.mutedForeground),
              isDense: true,
              constraints: const BoxConstraints(
                minHeight: NewTaskMeasures.search,
              ),
              prefixIcon: Padding(
                padding: const EdgeInsets.only(
                  left: NewTaskMeasures.searchPad,
                  right: NewTaskMeasures.searchGap,
                ),
                child: Line(
                  LineIcon.search,
                  size: NewTaskMeasures.searchIcon,
                  color: palette.mutedForeground,
                ),
              ),
              prefixIconConstraints: const BoxConstraints(),
              contentPadding: const EdgeInsets.symmetric(
                vertical: NewTaskMeasures.searchLine,
              ),
              enabledBorder: edge,
              focusedBorder: edge,
            ),
          ),
        ),
        if (found.isEmpty) Notice(words.taskNobody),
        _options(found.length, (_, index) {
          final assignee = found[index];
          return SheetOption(
            key: ValueKey(assignee.ref),
            leading: TaskFace(
              assignee.person,
              size: NewTaskMeasures.optionFace,
            ),
            name: assignee.person.name,
            aside: assignee.me ? words.me : null,
            chosen: assignee.ref == widget.chosen?.ref,
            onTap: () => Navigator.of(context).pop(assignee),
          );
        }),
      ],
    );
  }
}

/// The document to link, or to take off where it is [chosen]. No other
/// can be picked once [full].
Future<TaskDocument?> chooseDocument(
  BuildContext context,
  List<TaskDocument> documents,
  Set<String> chosen, {
  required bool full,
}) => _sheet(
  context,
  Builder(
    builder: (context) => Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (documents.isEmpty) Notice(Words.of(context).taskNoDocuments),
        _options(documents.length, (_, index) {
          final document = documents[index];
          final on = chosen.contains(document.link);
          return SheetOption(
            leading: Line(
              LineIcon.document,
              size: NewTaskMeasures.optionIcon,
              color: paletteOf(context).mutedForeground,
            ),
            name: document.title,
            chosen: on,
            onTap: on || !full
                ? () => Navigator.of(context).pop(document)
                : null,
          );
        }),
      ],
    ),
  ),
);

/// What a new answer button says. No two of a question say the same.
Future<String?> writeButton(BuildContext context, Set<String> taken) =>
    _sheet(context, _ButtonText(taken));

class _ButtonText extends StatefulWidget {
  const _ButtonText(this.taken);

  final Set<String> taken;

  @override
  State<_ButtonText> createState() => _ButtonTextState();
}

class _ButtonTextState extends State<_ButtonText> {
  var _label = '';

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final label = _label.trim();
    final problem = label.runes.length > _longestLabel
        ? words.taskLabelLong
        : widget.taken.contains(label)
        ? words.taskLabelTwice
        : null;
    final ready = label.isNotEmpty && problem == null;
    Future<void> add() async => Navigator.of(context).pop(label);
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: NewTaskMeasures.optionSide,
        vertical: NewTaskMeasures.searchTop,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: NewTaskMeasures.chipGap,
        children: [
          TextField(
            autofocus: true,
            onChanged: (label) => setState(() => _label = label),
            onSubmitted: (_) {
              if (ready) add();
            },
            inputFormatters: [FilteringTextInputFormatter.deny('\n')],
            style: NewTaskMeasures.name.style(palette.foreground),
            decoration: InputDecoration(
              hintText: words.taskButtonText,
              hintStyle: NewTaskMeasures.name.style(palette.mutedForeground),
              errorText: problem,
            ),
          ),
          ChoiceButtons([
            (
              label: words.taskAdd,
              primary: true,
              onPressed: ready ? add : null,
            ),
          ]),
        ],
      ),
    );
  }
}

/// What [chooseDay] answers where the day is taken off.
final noDay = DateTime(0);

/// A day, picked from its month. A [clearable] one can be taken off.
Future<DateTime?> chooseDay(
  BuildContext context, {
  required DateTime today,
  DateTime? chosen,
  bool clearable = false,
}) => _sheet(
  context,
  _Calendar(today: today, chosen: chosen, clearable: clearable),
);

class _Calendar extends StatefulWidget {
  const _Calendar({required this.today, this.chosen, required this.clearable});

  final bool clearable;

  final DateTime today;
  final DateTime? chosen;

  @override
  State<_Calendar> createState() => _CalendarState();
}

class _CalendarState extends State<_Calendar> {
  late var _month = DateTime(
    (widget.chosen ?? widget.today).year,
    (widget.chosen ?? widget.today).month,
  );

  void _turn(int by) =>
      setState(() => _month = DateTime(_month.year, _month.month + by));

  Widget _arrow(LineIcon icon, String tooltip, int by) => IconButton(
    onPressed: () => _turn(by),
    tooltip: tooltip,
    icon: Line(
      icon,
      size: NewTaskMeasures.monthIcon,
      color: paletteOf(context).foreground,
    ),
  );

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final locale = words.localeName;
    // Sunday first: the days of the month before that share its week.
    final lead = _month.weekday % 7;
    final days = DateTime(_month.year, _month.month + 1, 0).day;
    final weeks = (lead + days + 6) ~/ 7;
    DateTime day(int index) =>
        DateTime(_month.year, _month.month, 1 - lead + index);
    Widget week(Widget Function(int) cell) =>
        Row(children: [for (var i = 0; i < 7; i++) Expanded(child: cell(i))]);
    return MediaQuery.withClampedTextScaling(
      maxScaleFactor: ChatHeaderMeasures.maxTextScale,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          NewTaskMeasures.calendarSide,
          NewTaskMeasures.calendarTop,
          NewTaskMeasures.calendarSide,
          0,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            SizedBox(
              height: NewTaskMeasures.month,
              child: Row(
                children: [
                  _arrow(LineIcon.chevronBack, words.taskPrevMonth, -1),
                  Expanded(
                    child: Text(
                      DateFormat.yMMMM(locale).format(_month),
                      textAlign: TextAlign.center,
                      style: NewTaskMeasures.monthName.style(
                        palette.foreground,
                      ),
                    ),
                  ),
                  _arrow(LineIcon.chevronForward, words.taskNextMonth, 1),
                ],
              ),
            ),
            SizedBox(
              height: NewTaskMeasures.weekday,
              child: week(
                (i) => Center(
                  child: Text(
                    DateFormat.E(locale).format(day(i)),
                    style: NewTaskMeasures.weekdayName.style(
                      palette.mutedForeground,
                    ),
                  ),
                ),
              ),
            ),
            for (var w = 0; w < weeks; w++)
              week((i) => _day(day(w * 7 + i), locale)),
            if (widget.clearable)
              TextButton(
                onPressed: () => Navigator.of(context).pop(noDay),
                child: Text(
                  words.openClearDue,
                  style: NewTaskMeasures.date.style(palette.foreground),
                ),
              ),
          ],
        ),
      ),
    );
  }

  Widget _day(DateTime day, String locale) {
    final palette = paletteOf(context);
    final on = DateUtils.isSameDay(day, widget.chosen);
    final color = on
        ? palette.primaryForeground
        : day.month == _month.month
        ? palette.foreground
        : palette.mutedForeground;
    return Semantics(
      button: true,
      selected: on,
      label: DateFormat.yMMMMd(locale).format(day),
      excludeSemantics: true,
      onTap: () => Navigator.of(context).pop(day),
      child: InkWell(
        onTap: () => Navigator.of(context).pop(day),
        child: Container(
          height: NewTaskMeasures.day,
          alignment: Alignment.center,
          decoration: on
              ? BoxDecoration(
                  color: palette.primary,
                  borderRadius: BorderRadius.circular(
                    NewTaskMeasures.chipRadius,
                  ),
                )
              : null,
          child: Text(
            '${day.day}',
            style: (on ? NewTaskMeasures.chosenDate : NewTaskMeasures.date)
                .style(color),
          ),
        ),
      ),
    );
  }
}
