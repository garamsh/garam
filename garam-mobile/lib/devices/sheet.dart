import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/theme.dart';

/// A sheet that rises from the foot, as the drawings have one.
Future<T?> showSheet<T>(
  BuildContext context,
  WidgetBuilder builder, {
  double radius = SheetMeasures.radius,
  double scrim = SheetMeasures.scrim,
}) {
  final dark = Theme.of(context).brightness == Brightness.dark;
  return showModalBottomSheet<T>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    backgroundColor: paletteOf(context).popover,
    barrierColor: Colors.black.withValues(
      alpha: dark ? SheetMeasures.scrimDark : scrim,
    ),
    shape: RoundedRectangleBorder(
      borderRadius: BorderRadius.vertical(top: Radius.circular(radius)),
    ),
    builder: builder,
  );
}

/// The bar a sheet is drawn down by.
class SheetGrab extends StatelessWidget {
  const SheetGrab({super.key});

  @override
  Widget build(BuildContext context) => Center(
    child: Container(
      width: SheetMeasures.grabWidth,
      height: SheetMeasures.grabHeight,
      margin: const EdgeInsets.only(bottom: SheetMeasures.grabBottom),
      decoration: ShapeDecoration(
        color: paletteOf(context).input,
        shape: const StadiumBorder(),
      ),
    ),
  );
}
