import Cocoa
import CoreLocation
import CoreWLAN
import Foundation

// A tiny LSUIElement helper. macOS requires Location Services for SSID/BSSID,
// so this app owns that permission and publishes the current Wi-Fi name to the
// PC Agent config directory. It never sends the SSID anywhere else.

final class Delegate: NSObject, CLLocationManagerDelegate {
    let manager = CLLocationManager()
    let outputURL: URL

    override init() {
        let base = FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent("Library/Application Support/pc-agent", isDirectory: true)
        try? FileManager.default.createDirectory(
            at: base,
            withIntermediateDirectories: true,
            attributes: [.posixPermissions: 0o700]
        )
        outputURL = base.appendingPathComponent("wifi.json")
        super.init()
        manager.delegate = self
    }

    func start() {
        write()
        if manager.authorizationStatus == .notDetermined {
            manager.requestWhenInUseAuthorization()
        }
    }

    func locationManagerDidChangeAuthorization(_ manager: CLLocationManager) {
        write()
    }

    func write() {
        let status = manager.authorizationStatus
        var ssid = ""
        var bssid = ""
        if status == .authorized || status == .authorizedAlways {
            if let interface = CWWiFiClient.shared().interface() {
                ssid = interface.ssid() ?? ""
                bssid = interface.bssid() ?? ""
            }
        }
        let payload: [String: Any] = [
            "ssid": ssid,
            "bssid": bssid,
            "authorized": status == .authorized || status == .authorizedAlways,
            "location_enabled": CLLocationManager.locationServicesEnabled(),
            "updated_at": ISO8601DateFormatter().string(from: Date()),
        ]
        if let data = try? JSONSerialization.data(withJSONObject: payload, options: []) {
            try? data.write(to: outputURL, options: .atomic)
            try? FileManager.default.setAttributes(
                [.posixPermissions: 0o600],
                ofItemAtPath: outputURL.path
            )
        }
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.accessory)
let delegate = Delegate()
Timer.scheduledTimer(withTimeInterval: 5, repeats: true) { _ in delegate.write() }
DispatchQueue.main.async {
    app.activate(ignoringOtherApps: true)
    delegate.start()
}
app.run()
