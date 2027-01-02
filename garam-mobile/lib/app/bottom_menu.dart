import 'dart:math';

import 'package:flutter/material.dart';

import '../design/drawn.dart';
import '../design/glass.dart';
import '../design/icons.dart';
import '../design/theme.dart';
import '../design/measures.dart';
import 'tab_shell.dart';

LineIcon _iconOf(AppTab tab, {required bool floating}) => switch (tab) {
  // The new frame's home is the Inbox.
  AppTab.home => floating ? LineIcon.inbox : LineIcon.home,
  AppTab.chat => LineIcon.chat,
  AppTab.team => LineIcon.team,
  AppTab.cowork => LineIcon.cowork,
};

class BottomMenu extends StatelessWidget {
  const BottomMenu({
    super.key,
    required this.labels,
    required this.selected,
    required this.onChoose,
    required this.inset,
    this.waiting = 0,
    this.floating = false,
  });

  /// The new frame's menu: a see-through pill over the screen's foot.
  final bool floating;

  /// How many turns wait, shown on home while another screen is.
  final int waiting;

  final Map<AppTab, String> labels;
  final AppTab selected;
  final void Function(AppTab) onChoose;
  final double inset;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final row = MediaQuery.withClampedTextScaling(
      maxScaleFactor: MenuMeasures.maxTextScale,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: MenuMeasures.height),
        child: Row(
          children: [
            for (final tab in labels.keys)
              Expanded(
                child: _Tab(
                  key: ValueKey(tab),
                  icon: _iconOf(tab, floating: floating),
                  label: labels[tab]!,
                  selected: tab == selected,
                  floating: floating,
                  count: tab == AppTab.home && tab != selected ? waiting : 0,
                  onTap: () => onChoose(tab),
                ),
              ),
          ],
        ),
      ),
    );
    if (!floating) {
      return ColoredBox(
        color: palette.background,
        child: Padding(
          padding: EdgeInsets.fromLTRB(
            MenuMeasures.side,
            0,
            MenuMeasures.side,
            inset,
          ),
          child: row,
        ),
      );
    }
    return Stack(
      alignment: Alignment.bottomCenter,
      children: [
        const Positioned(left: 0, right: 0, bottom: 0, child: BottomFade()),
        Padding(
          padding: EdgeInsets.fromLTRB(
            Places.menuSide,
            0,
            Places.menuSide,
            // Never onto the system's bar.
            max(Places.menuBottom, inset + MenuMeasures.overInset),
          ),
          child: Glass(
            radius: Places.menuRadius,
            child: Material(
              type: MaterialType.transparency,
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: MenuMeasures.floatingSide,
                ),
                child: row,
              ),
            ),
          ),
        ),
      ],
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
    required this.floating,
  });

  final bool floating;
  final int count;
  final LineIcon icon;
  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final color = selected
        ? palette.foreground
        : floating
        ? palette.onGlass
        : palette.mutedForeground;
    final labelSpec = switch ((floating, selected)) {
      (true, true) => MenuMeasures.floatingSelectedLabel,
      (true, false) => MenuMeasures.floatingLabel,
      (false, true) => MenuMeasures.selectedLabel,
      (false, false) => MenuMeasures.label,
    };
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
                    size: floating
                        ? MenuMeasures.floatingIcon
                        : MenuMeasures.icon,
                    color: color,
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
              Text(label, maxLines: 1, style: labelSpec.style(color)),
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
