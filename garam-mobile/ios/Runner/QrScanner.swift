import AVFoundation
import Flutter
import UIKit

// The camera's view that reads QR codes (lib/devices/phone_scanner.dart).
// It hands on the text of a code and keeps no frame.
final class QrScanner: NSObject, FlutterPlatformViewFactory {
  private let messenger: FlutterBinaryMessenger

  init(messenger: FlutterBinaryMessenger) {
    self.messenger = messenger
  }

  func create(
    withFrame frame: CGRect, viewIdentifier viewId: Int64, arguments args: Any?
  ) -> FlutterPlatformView {
    QrView(
      FlutterMethodChannel(name: "sh.garam.mobile/qr/\(viewId)", binaryMessenger: messenger))
  }
}

private final class Preview: UIView {
  override class var layerClass: AnyClass { AVCaptureVideoPreviewLayer.self }

  var video: AVCaptureVideoPreviewLayer { layer as! AVCaptureVideoPreviewLayer }
}

private final class QrView: NSObject, FlutterPlatformView, AVCaptureMetadataOutputObjectsDelegate {
  private let channel: FlutterMethodChannel
  private let preview = Preview()
  private let session = AVCaptureSession()
  // Starting and stopping the camera block the thread that asks.
  private let queue = DispatchQueue(label: "sh.garam.mobile.qr")
  private var wanted = false
  private var asking = false

  init(_ channel: FlutterMethodChannel) {
    self.channel = channel
    super.init()
    preview.video.session = session
    preview.video.videoGravity = .resizeAspectFill
    NotificationCenter.default.addObserver(
      self, selector: #selector(broke), name: .AVCaptureSessionRuntimeError, object: session)
    channel.setMethodCallHandler { [weak self] call, result in
      switch call.method {
      case "start": self?.start()
      case "stop": self?.stop()
      case "settings":
        if let url = URL(string: UIApplication.openSettingsURLString) {
          UIApplication.shared.open(url)
        }
      default:
        result(FlutterMethodNotImplemented)
        return
      }
      result(nil)
    }
  }

  deinit {
    channel.setMethodCallHandler(nil)
    let session = session
    queue.async { session.stopRunning() }
  }

  func view() -> UIView { preview }

  @objc private func broke() { failed() }

  private func start() {
    wanted = true
    switch AVCaptureDevice.authorizationStatus(for: .video) {
    case .authorized:
      channel.invokeMethod("allowed", arguments: nil)
      run()
    case .notDetermined:
      if asking { return }
      asking = true
      AVCaptureDevice.requestAccess(for: .video) { [weak self] granted in
        DispatchQueue.main.async {
          guard let self else { return }
          self.asking = false
          if !granted {
            self.channel.invokeMethod("denied", arguments: nil)
          } else if self.wanted {
            self.run()
          }
        }
      }
    default:
      channel.invokeMethod("denied", arguments: nil)
    }
  }

  private func stop() {
    wanted = false
    queue.async { [session] in session.stopRunning() }
  }

  private func run() {
    queue.async { [weak self] in
      guard let self else { return }
      if self.session.inputs.isEmpty { self.prepare() }
      if !self.session.inputs.isEmpty { self.session.startRunning() }
      if !self.session.isRunning { self.failed() }
    }
  }

  private func failed() {
    DispatchQueue.main.async { [weak self] in
      guard let self, self.wanted else { return }
      self.channel.invokeMethod("failed", arguments: nil)
    }
  }

  private func prepare() {
    guard let camera = AVCaptureDevice.default(for: .video),
      let input = try? AVCaptureDeviceInput(device: camera)
    else { return }
    let output = AVCaptureMetadataOutput()
    session.beginConfiguration()
    defer { session.commitConfiguration() }
    guard session.canAddInput(input), session.canAddOutput(output) else { return }
    session.addInput(input)
    session.addOutput(output)
    output.setMetadataObjectsDelegate(self, queue: .main)
    output.metadataObjectTypes = [.qr]
  }

  func metadataOutput(
    _ output: AVCaptureMetadataOutput, didOutput found: [AVMetadataObject],
    from connection: AVCaptureConnection
  ) {
    guard wanted else { return }
    for case let code as AVMetadataMachineReadableCodeObject in found {
      if let text = code.stringValue { channel.invokeMethod("read", arguments: text) }
    }
  }
}
