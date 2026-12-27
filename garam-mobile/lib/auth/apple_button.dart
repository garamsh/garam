import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../design/measures.dart';
import '../design/provider_colours.dart';

/// Apple's own Sign in with Apple button (AppleSignIn.swift), drawn and
/// named for a screen reader by the system. iPhone only.
class AppleButton extends StatelessWidget {
  const AppleButton({
    super.key,
    required this.onPressed,
    this.busy = false,
    this.continues = false,
  });

  static const viewType = 'sh.garam.mobile/apple-button';

  final VoidCallback onPressed;
  final bool busy;

  /// Says "Continue with Apple", where the press may make an account.
  final bool continues;

  @override
  Widget build(BuildContext context) {
    final brightness = Theme.of(context).brightness;
    return SizedBox(
      height: StartMeasures.appleButtonHeight,
      child: IgnorePointer(
        ignoring: busy,
        child: Opacity(
          opacity: busy ? ButtonMeasures.busy : 1,
          child: UiKitView(
            // The view takes its look once, so another theme is another
            // view.
            key: ValueKey(brightness),
            viewType: viewType,
            creationParams: <String, Object>{
              'radius': ButtonMeasures.tallRadius,
              'continues': continues,
              if (brightness == Brightness.light)
                'edge': ProviderColours.edgeBeside(brightness).toARGB32(),
            },
            creationParamsCodec: const StandardMessageCodec(),
            onPlatformViewCreated: (id) =>
                MethodChannel('$viewType/$id')
                    .setMethodCallHandler((_) async => onPressed()),
          ),
        ),
      ),
    );
  }
}
