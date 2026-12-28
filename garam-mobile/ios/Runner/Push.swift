import Flutter
import UIKit
import UserNotifications

// Waking this phone by APNs (lib/notices/phone_push.dart). The system
// shows what a push says, and it is registered for only once the owner
// allowed notifications. All of it runs on the main thread.
enum Push {
  // APNs may answer neither way, as where the phone is offline.
  private static let patience = 30.0

  private static var waiting: [FlutterResult] = []

  static func register(with messenger: FlutterBinaryMessenger) {
    FlutterMethodChannel(name: "sh.garam.mobile/push", binaryMessenger: messenger)
      .setMethodCallHandler { call, result in
        switch call.method {
        case "may": allowed { result($0 ? "allowed" : "off") }
        case "prompts": result(true)
        case "ask": ask(result)
        case "start": start(result)
        case "stop":
          stop()
          result(true)
        case "settings":
          openSettings()
          result(true)
        case "begun": result(UIApplication.shared.isRegisteredForRemoteNotifications)
        default: result(FlutterMethodNotImplemented)
        }
      }
  }

  private static func allowed(_ then: @escaping (Bool) -> Void) {
    UNUserNotificationCenter.current().getNotificationSettings { settings in
      DispatchQueue.main.async {
        switch settings.authorizationStatus {
        case .authorized, .provisional, .ephemeral: then(true)
        default: then(false)
        }
      }
    }
  }

  private static func ask(_ result: @escaping FlutterResult) {
    UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) {
      granted, _ in
      DispatchQueue.main.async { result(granted) }
    }
  }

  private static func start(_ result: @escaping FlutterResult) {
    allowed { may in
      guard may else { return result(nil) }
      waiting.append(result)
      UIApplication.shared.registerForRemoteNotifications()
      DispatchQueue.main.asyncAfter(deadline: .now() + patience) { registered(nil) }
    }
  }

  private static func stop() {
    registered(nil)
    UIApplication.shared.unregisterForRemoteNotifications()
    UNUserNotificationCenter.current().removeAllDeliveredNotifications()
  }

  private static func openSettings() {
    guard let url = URL(string: UIApplication.openNotificationSettingsURLString) else { return }
    UIApplication.shared.open(url)
  }

  // APNs gave the device token, or none.
  static func registered(_ token: Data?) {
    let hex = token?.map { String(format: "%02x", $0) }.joined()
    let answered = waiting
    waiting = []
    for result in answered { result(hex) }
  }
}
