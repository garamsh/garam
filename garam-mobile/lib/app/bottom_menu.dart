import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/theme.dart';
import '../design/type.dart';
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
  });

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
        padding: EdgeInsets.fromLTRB(6, 0, 6, inset),
        // As the system's own bars, the labels grow only so far.
        child: MediaQuery.withClampedTextScaling(
          maxScaleFactor: 1.3,
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 60),
            child: Row(
              children: [
                for (final tab in AppTab.values)
                  Expanded(
                    child: _Tab(
                      key: ValueKey(tab),
                      icon: _icons[tab]!,
                      label: labels[tab]!,
                      selected: tab == selected,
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
  });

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
      label: label,
      excludeSemantics: true,
      onTap: onTap,
      child: InkResponse(
        onTap: onTap,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 52),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Line(icon, size: 24, color: color, stroke: selected ? 2.1 : 1.7),
              const SizedBox(height: 3),
              Text(
                label,
                maxLines: 1,
                style: textStyle(
                  size: 11.5,
                  weight: selected ? 650 : 500,
                  height: 1.2,
                  color: color,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
