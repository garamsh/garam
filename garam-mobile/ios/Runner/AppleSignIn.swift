import AuthenticationServices
import Flutter
import UIKit

/// Sign in with Apple and its button, for lib/auth.
final class AppleSignIn: NSObject {
  private var answer: FlutterResult?

  static func register(with registrar: FlutterApplicationRegistrar) {
    let messenger = registrar.messenger()
    let handler = AppleSignIn()
    FlutterMethodChannel(name: "sh.garam.mobile/apple", binaryMessenger: messenger)
      .setMethodCallHandler { call, result in handler.handle(call, result) }
    registrar.register(
      AppleButtonFactory(messenger: messenger), withId: "sh.garam.mobile/apple-button")
  }

  private func handle(_ call: FlutterMethodCall, _ result: @escaping FlutterResult) {
    guard call.method == "signIn", let nonce = call.arguments as? String else {
      result(FlutterMethodNotImplemented)
      return
    }
    guard answer == nil else {
      result(FlutterError(code: "busy", message: nil, details: nil))
      return
    }
    answer = result
    let request = ASAuthorizationAppleIDProvider().createRequest()
    request.requestedScopes = [.fullName, .email]
    // Apple writes the nonce into the token as it is given here.
    request.nonce = nonce
    let controller = ASAuthorizationController(authorizationRequests: [request])
    controller.delegate = self
    controller.presentationContextProvider = self
    controller.performRequests()
  }

  private func finish(_ value: Any?) {
    answer?(value)
    answer = nil
  }
}

extension AppleSignIn: ASAuthorizationControllerDelegate {
  func authorizationController(
    controller: ASAuthorizationController,
    didCompleteWithAuthorization authorization: ASAuthorization
  ) {
    guard
      let credential = authorization.credential as? ASAuthorizationAppleIDCredential,
      let data = credential.identityToken,
      let token = String(data: data, encoding: .utf8)
    else {
      finish(FlutterError(code: "no_token", message: nil, details: nil))
      return
    }
    var given = ["idToken": token]
    // Apple tells the name on the first authorization alone.
    if let name = credential.fullName {
      let formatted = PersonNameComponentsFormatter().string(from: name)
      if !formatted.isEmpty { given["name"] = formatted }
    }
    finish(given)
  }

  func authorizationController(
    controller: ASAuthorizationController, didCompleteWithError error: Error
  ) {
    if (error as? ASAuthorizationError)?.code == .canceled {
      finish(nil)
    } else {
      finish(FlutterError(code: "failed", message: nil, details: nil))
    }
  }
}

extension AppleSignIn: ASAuthorizationControllerPresentationContextProviding {
  func presentationAnchor(for controller: ASAuthorizationController) -> ASPresentationAnchor {
    let windows = UIApplication.shared.connectedScenes
      .compactMap { $0 as? UIWindowScene }
      .flatMap { $0.windows }
    return windows.first { $0.isKeyWindow } ?? ASPresentationAnchor()
  }
}

/// ASAuthorizationAppleIDButton as a Flutter view. A press is told to the
/// view's own channel.
private final class AppleButtonFactory: NSObject, FlutterPlatformViewFactory {
  private let messenger: FlutterBinaryMessenger

  init(messenger: FlutterBinaryMessenger) {
    self.messenger = messenger
    super.init()
  }

  func createArgsCodec() -> FlutterMessageCodec & NSObjectProtocol {
    FlutterStandardMessageCodec.sharedInstance()
  }

  func create(
    withFrame frame: CGRect, viewIdentifier viewId: Int64, arguments args: Any?
  ) -> FlutterPlatformView {
    AppleButton(
      frame: frame,
      channel: FlutterMethodChannel(
        name: "sh.garam.mobile/apple-button/\(viewId)", binaryMessenger: messenger),
      arguments: args as? [String: Any] ?? [:])
  }
}

private final class AppleButton: NSObject, FlutterPlatformView {
  private let button: ASAuthorizationAppleIDButton
  private let channel: FlutterMethodChannel

  init(frame: CGRect, channel: FlutterMethodChannel, arguments: [String: Any]) {
    self.channel = channel
    button = ASAuthorizationAppleIDButton(
      authorizationButtonType: arguments["continues"] as? Bool == true ? .continue : .signIn,
      authorizationButtonStyle: .white)
    super.init()
    button.frame = frame
    button.cornerRadius = arguments["radius"] as? CGFloat ?? 0
    // The light theme's button is white on white, so it takes an edge.
    if let edge = arguments["edge"] as? Int {
      button.layer.cornerRadius = button.cornerRadius
      button.layer.borderWidth = 1
      button.layer.borderColor =
        UIColor(
          red: CGFloat((edge >> 16) & 0xff) / 255,
          green: CGFloat((edge >> 8) & 0xff) / 255,
          blue: CGFloat(edge & 0xff) / 255,
          alpha: 1
        ).cgColor
    }
    button.addTarget(self, action: #selector(pressed), for: .touchUpInside)
  }

  func view() -> UIView { button }

  @objc private func pressed() {
    channel.invokeMethod("pressed", arguments: nil)
  }
}
