import Flutter
import UIKit

@main
@objc class AppDelegate: FlutterAppDelegate, FlutterImplicitEngineDelegate {
  override func application(
    _ application: UIApplication,
    didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?
  ) -> Bool {
    return super.application(application, didFinishLaunchingWithOptions: launchOptions)
  }

  override func application(
    _ application: UIApplication,
    didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data
  ) {
    Push.registered(deviceToken)
    super.application(
      application, didRegisterForRemoteNotificationsWithDeviceToken: deviceToken)
  }

  override func application(
    _ application: UIApplication,
    didFailToRegisterForRemoteNotificationsWithError error: Error
  ) {
    Push.registered(nil)
    super.application(application, didFailToRegisterForRemoteNotificationsWithError: error)
  }

  func didInitializeImplicitFlutterEngine(_ engineBridge: FlutterImplicitEngineBridge) {
    GeneratedPluginRegistrant.register(with: engineBridge.pluginRegistry)
    DeviceKey.register(with: engineBridge.applicationRegistrar.messenger())
    PhoneKeys.register(with: engineBridge.applicationRegistrar.messenger())
    Push.register(with: engineBridge.applicationRegistrar.messenger())
    AppleSignIn.register(with: engineBridge.applicationRegistrar)
    engineBridge.applicationRegistrar.register(
      QrScanner(messenger: engineBridge.applicationRegistrar.messenger()),
      withId: "sh.garam.mobile/qr")
    FlutterMethodChannel(
      name: "sh.garam.mobile/clock",
      binaryMessenger: engineBridge.applicationRegistrar.messenger()
    ).setMethodCallHandler { call, result in
      guard call.method == "running" else {
        result(FlutterMethodNotImplemented)
        return
      }
      // Counts the time asleep, and nobody can set it.
      var base = mach_timebase_info_data_t()
      mach_timebase_info(&base)
      let nanos = mach_continuous_time() / UInt64(base.denom) * UInt64(base.numer)
      result(Int64(nanos / 1_000_000))
    }
    // Flutter does not report Reduce Transparency.
    FlutterMethodChannel(
      name: "sh.garam.mobile/transparency",
      binaryMessenger: engineBridge.applicationRegistrar.messenger()
    ).setMethodCallHandler { call, result in
      guard call.method == "reduced" else {
        result(FlutterMethodNotImplemented)
        return
      }
      result(UIAccessibility.isReduceTransparencyEnabled)
    }
  }
}
