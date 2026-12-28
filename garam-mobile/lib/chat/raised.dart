import 'package:flutter/rendering.dart';
import 'package:flutter/widgets.dart';

/// Draws [child] [by] higher than its place and takes that much less
/// room, so that what is above may reach into its top.
class Raised extends SingleChildRenderObjectWidget {
  const Raised({super.key, required this.by, required super.child});

  final double by;

  @override
  RenderObject createRenderObject(BuildContext context) => _RenderRaised(by);

  @override
  void updateRenderObject(BuildContext context, RenderObject renderObject) =>
      (renderObject as _RenderRaised).by = by;
}

class _RenderRaised extends RenderShiftedBox {
  _RenderRaised(this._by) : super(null);

  double _by;

  set by(double value) {
    if (value == _by) return;
    _by = value;
    markNeedsLayout();
  }

  @override
  void performLayout() {
    child!.layout(constraints, parentUsesSize: true);
    (child!.parentData! as BoxParentData).offset = Offset(0, -_by);
    size = constraints.constrain(
      Size(child!.size.width, child!.size.height - _by),
    );
  }
}
