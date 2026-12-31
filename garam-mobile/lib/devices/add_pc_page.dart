import 'package:flutter/material.dart';

import '../auth/lock_gate.dart';
import '../design/back_arrow.dart';
import '../design/measures.dart';
import 'device_list.dart';
import 'devices_port.dart';

/// The devices on their own page, with the adding of a PC already begun.
class AddPcPage extends StatelessWidget {
  const AddPcPage({super.key, required this.port, required this.now});

  final DevicesPort port;
  final DateTime Function() now;

  @override
  Widget build(BuildContext context) => Concealed(
    child: Scaffold(
      body: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const SizedBox(
              height: ChatHeaderMeasures.minHeight,
              child: Padding(
                padding: EdgeInsets.only(left: ChatHeaderMeasures.start),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: BackArrow(),
                ),
              ),
            ),
            Expanded(
              child: ListView(
                children: [
                  DeviceList(port: port, now: now, adds: DeviceKind.computer),
                ],
              ),
            ),
          ],
        ),
      ),
    ),
  );
}
