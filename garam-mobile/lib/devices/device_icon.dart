import '../design/icons.dart';
import 'devices_port.dart';

/// The mark of a device of [kind].
LineIcon deviceIcon(DeviceKind kind) => switch (kind) {
  DeviceKind.phone => LineIcon.phone,
  DeviceKind.computer => LineIcon.computer,
  DeviceKind.browser => LineIcon.globe,
};
