import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/theme.dart';
import '../design/measures.dart';
import 'tab_shell.dart';

const _icons = {
  AppTab.home: LineIcon.home,
  AppTab.chat: LineIcon.chat,
  AppTab.cowork: LineIcon.cowork,
};

class BottomMenu extends StatelessWidget {
  const BottomMenu({
    super.key,
    required this.labels,
    required this.selected,
    required this.onChoose,
    required this.inset,
    this.waiting = 0,
  });

  /// How many turns wait, shown on home while another screen is.
  final int waiting;

  final Map<AppTab, String> labels;
  final AppTab selected;
  final void Function(AppTab) onChoose;
  final double inset;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return ColoredBox(
      color: palette.background,
      child: Padding(
        padding: EdgeInsets.fromLTRB(
          MenuMeasures.side,
          0,
          MenuMeasures.side,
          inset,
        ),
        child: MediaQuery.withClampedTextScaling(
          maxScaleFactor: MenuMeasures.maxTextScale,
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: MenuMeasures.height),
            child: Row(
              children: [
                for (final tab in AppTab.values)
                  Expanded(
                    child: _Tab(
                      key: ValueKey(tab),
                      icon: _icons[tab]!,
                      label: labels[tab]!,
                      selected: tab == selected,
                      count: tab == AppTab.home && tab != selected
                          ? waiting
                          : 0,
                      onTap: () => onChoose(tab),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _Tab extends StatelessWidget {
  const _Tab({
    super.key,
    required this.icon,
    required this.label,
    required this.selected,
    required this.onTap,
    required this.count,
  });

  final int count;
  final LineIcon icon;
  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final color = selected ? palette.foreground : palette.mutedForeground;
    return Semantics(
      button: true,
      selected: selected,
      label: count > 0 ? '$label, $count' : label,
      excludeSemantics: true,
      onTap: onTap,
      child: InkResponse(
        onTap: onTap,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: MenuMeasures.tabHeight),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Stack(
                clipBehavior: Clip.none,
                children: [
                  Line(
                    icon,
                    size: MenuMeasures.icon,
                    color: color,
                    stroke: selected
                        ? MenuMeasures.selectedStroke
                        : MenuMeasures.stroke,
                  ),
                  if (count > 0)
                    Positioned(
                      left: MenuMeasures.badgeStart,
                      top: -MenuMeasures.badgeRise,
                      child: _Badge(count),
                    ),
                ],
              ),
              const SizedBox(height: MenuMeasures.labelGap),
              Text(
                label,
                maxLines: 1,
                style:
                    (selected ? MenuMeasures.selectedLabel : MenuMeasures.label)
                        .style(color),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Badge extends StatelessWidget {
  const _Badge(this.count);

  final int count;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Container(
      constraints: const BoxConstraints(minWidth: MenuMeasures.badge),
      height: MenuMeasures.badge,
      padding: const EdgeInsets.symmetric(horizontal: MenuMeasures.badgeSide),
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: palette.primary,
        borderRadius: BorderRadius.circular(MenuMeasures.badge),
        boxShadow: [
          BoxShadow(
            color: palette.background,
            spreadRadius: MenuMeasures.badgeRing,
          ),
        ],
      ),
      child: Text(
        '$count',
        textScaler: TextScaler.noScaling,
        style: MenuMeasures.badgeText.style(palette.primaryForeground),
      ),
    );
  }
}
