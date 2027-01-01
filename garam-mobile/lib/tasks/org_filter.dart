/// Looking at one organization alone, where the person is in more than
/// one.
library;

import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../devices/sheet.dart';
import '../l10n/app_localizations.dart';
import 'task_sheets.dart';
import 'tasks_port.dart';

/// The button under the title that says what is looked at.
class OrgChip extends StatelessWidget {
  const OrgChip(this.org, {super.key, required this.onPressed});

  /// Null for all of them.
  final TaskOrg? org;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final org = this.org;
    return Align(
      alignment: Alignment.centerLeft,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          HomeMeasures.side,
          0,
          HomeMeasures.side,
          OrgFilterMeasures.bottom,
        ),
        child: MergeSemantics(
          child: Semantics(
            button: true,
            child: InkWell(
              onTap: onPressed,
              customBorder: const StadiumBorder(),
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  minHeight: OrgFilterMeasures.target,
                ),
                child: Center(
                  widthFactor: 1,
                  heightFactor: 1,
                  child: Container(
                    constraints: const BoxConstraints(
                      minHeight: OrgFilterMeasures.chip,
                    ),
                    padding: const EdgeInsets.only(
                      left: OrgFilterMeasures.start,
                      right: OrgFilterMeasures.end,
                    ),
                    decoration: ShapeDecoration(
                      color: palette.muted,
                      shape: const StadiumBorder(),
                    ),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      spacing: OrgFilterMeasures.gap,
                      children: [
                        if (org != null)
                          OrgMark(org.name, size: NewTaskMeasures.orgMark),
                        Flexible(
                          child: Text(
                            org?.name ?? Words.of(context).orgAll,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: OrgFilterMeasures.name.style(
                              palette.foreground,
                            ),
                          ),
                        ),
                        Line(
                          LineIcon.chevronDown,
                          size: OrgFilterMeasures.chevron,
                          color: palette.mutedForeground,
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// What was picked of the sheet: null [org] for all of them.
typedef OrgPick = ({TaskOrg? org});

/// [count] answers how many there are of one, or of all where null; it
/// answers null where that cannot be read. Nothing is said of none.
Future<OrgPick?> chooseOrgFilter(
  BuildContext context,
  List<TaskOrg> orgs,
  TaskOrg? chosen,
  Future<int?> Function(TaskOrg? org) count,
) => showSheet<OrgPick>(
  context,
  radius: NewTaskMeasures.sheetRadius,
  scrim: TaskScreenMeasures.sheetScrim,
  (context) => SafeArea(
    top: false,
    child: SingleChildScrollView(
      padding: const EdgeInsets.only(
        top: TaskScreenMeasures.sheetTop + TaskScreenMeasures.documentsTop,
        bottom: TaskScreenMeasures.sheetBottom,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          for (final org in [null, ...orgs])
            _Row(
              org,
              chosen: org?.slug == chosen?.slug,
              count: () => count(org),
            ),
        ],
      ),
    ),
  ),
);

class _Row extends StatefulWidget {
  const _Row(this.org, {required this.chosen, required this.count});

  final TaskOrg? org;
  final bool chosen;
  final Future<int?> Function() count;

  @override
  State<_Row> createState() => _RowState();
}

class _RowState extends State<_Row> {
  late final Future<int?> _count = widget.count();

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final org = widget.org;
    return MergeSemantics(
      child: Semantics(
        button: true,
        selected: widget.chosen,
        child: InkWell(
          onTap: () => Navigator.of(context).pop<OrgPick>((org: org)),
          child: Container(
            constraints: const BoxConstraints(
              minHeight: TaskScreenMeasures.sheetRow,
            ),
            padding: const EdgeInsets.symmetric(
              horizontal: TaskScreenMeasures.sheetSide,
            ),
            child: Row(
              spacing: TaskScreenMeasures.sheetGap,
              children: [
                if (org == null)
                  SizedBox.square(
                    dimension: OrgFilterMeasures.mark,
                    child: Center(
                      child: Line(
                        LineIcon.list,
                        size: TaskScreenMeasures.sheetIcon,
                        color: palette.mutedForeground,
                      ),
                    ),
                  )
                else
                  OrgMark(org.name, size: OrgFilterMeasures.mark),
                Expanded(
                  child: Text(
                    org?.name ?? words.orgAll,
                    style: TaskScreenMeasures.sheetName.style(
                      palette.foreground,
                    ),
                  ),
                ),
                FutureBuilder<int?>(
                  future: _count,
                  builder: (context, snapshot) => Text(
                    switch (snapshot.data) {
                      null || 0 => '',
                      final count => '$count',
                    },
                    style: OrgFilterMeasures.count.style(
                      palette.mutedForeground,
                    ),
                  ),
                ),
                SizedBox(
                  width: TaskScreenMeasures.sheetIcon,
                  child: widget.chosen
                      ? Line(
                          LineIcon.check,
                          size: TaskScreenMeasures.sheetIcon,
                          color: palette.foreground,
                        )
                      : null,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
