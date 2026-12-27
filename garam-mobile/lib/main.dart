import 'package:flutter/widgets.dart';

import 'app/garam_app.dart';
import 'auth/device_lock.dart';
import 'host/unlinked_host.dart';

void main() => runApp(GaramApp(host: const UnlinkedHost(), lock: DeviceLock()));
