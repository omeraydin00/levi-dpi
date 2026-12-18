import Mobile
import NetworkExtension
import os

/// Telefonun trafiğini yerel bir tünel arayüzüne alır ve Go çekirdeğine
/// verir. Trafik başka bir sunucuya gitmez; çekirdek her bağlantıyı
/// doğrudan hedefe kendisi açar.
final class PacketTunnelProvider: NEPacketTunnelProvider {
    // Tünelin içindeki adresler. Dışarıda bir karşılıkları yok.
    private static let address4 = "10.111.222.1"
    private static let dns4 = "10.111.222.2"
    private static let address6 = "fd66:6465:6c67::1"
    private static let mtu = 1500
    /// utun aygıtlarının her paketin başına koyduğu başlığın uzunluğu.
    private static let utunHeaderLength = 4

    private let sink = LogSink()

    override func startTunnel(
        options: [String: NSObject]?,
        completionHandler: @escaping (Error?) -> Void
    ) {
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: Self.dns4)
        settings.mtu = NSNumber(value: Self.mtu)

        let v4 = NEIPv4Settings(addresses: [Self.address4], subnetMasks: ["255.255.255.0"])
        v4.includedRoutes = [NEIPv4Route.default()]
        settings.ipv4Settings = v4

        let v6 = NEIPv6Settings(addresses: [Self.address6], networkPrefixLengths: [64])
        v6.includedRoutes = [NEIPv6Route.default()]
        settings.ipv6Settings = v6

        let dns = NEDNSSettings(servers: [Self.dns4])
        dns.matchDomains = [""]  // bütün adlar tünelin DNS'ine sorulsun
        settings.dnsSettings = dns

        setTunnelNetworkSettings(settings) { [weak self] error in
            guard let self else { return }
            if let error {
                completionHandler(error)
                return
            }
            guard let fd = self.tunnelFileDescriptor else {
                completionHandler(TunnelError.noDescriptor)
                return
            }
            // Çekirdek tanıtıcıyı kapatırken sisteminkine dokunmasın diye
            // kopyasını veriyoruz.
            let owned = dup(fd)
            var failure: NSError?
            MobileStart(Int(owned), Self.mtu, Self.utunHeaderLength, self.sink, &failure)
            completionHandler(failure)
        }
    }

    override func stopTunnel(
        with reason: NEProviderStopReason,
        completionHandler: @escaping () -> Void
    ) {
        MobileStop()
        completionHandler()
    }

    /// Uygulama, bu oturumda açılan sitelerin listesini buradan ister.
    override func handleAppMessage(_ messageData: Data, completionHandler: ((Data?) -> Void)?) {
        completionHandler?(MobileOpened().data(using: .utf8))
    }

    /// NetworkExtension tünel arayüzünün dosya tanıtıcısını doğrudan
    /// vermez. Açık tanıtıcılar arasında utun denetim soketi olanı
    /// bulmak, WireGuard'ın da kullandığı bilinen yöntemdir.
    private var tunnelFileDescriptor: Int32? {
        var info = ctl_info()
        withUnsafeMutablePointer(to: &info.ctl_name) {
            $0.withMemoryRebound(to: CChar.self, capacity: MemoryLayout.size(ofValue: $0.pointee)) {
                _ = strcpy($0, "com.apple.net.utun_control")
            }
        }
        // <sys/kern_control.h> içindeki CTLIOCGINFO; Swift'e aktarılmıyor.
        let ctliocginfo: UInt = 0xC064_4E03
        for fd: Int32 in 0...1024 {
            var addr = sockaddr_ctl()
            var len = socklen_t(MemoryLayout<sockaddr_ctl>.size)
            let peer = withUnsafeMutablePointer(to: &addr) {
                $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
                    getpeername(fd, $0, &len)
                }
            }
            if peer != 0 || addr.sc_family != UInt8(AF_SYSTEM) {
                continue
            }
            if info.ctl_id == 0, ioctl(fd, ctliocginfo, &info) != 0 {
                continue
            }
            if addr.sc_id == info.ctl_id {
                return fd
            }
        }
        return nil
    }
}

enum TunnelError: LocalizedError {
    case noDescriptor

    var errorDescription: String? {
        switch self {
        case .noDescriptor: return "Tünel arayüzü bulunamadı."
        }
    }
}

/// Çekirdeğin olay satırlarını sistem günlüğüne yazar (Konsol uygulamasında
/// "app.levidpi" ile süzülebilir).
final class LogSink: NSObject, MobileLoggerProtocol {
    private let logger = Logger(subsystem: "app.levidpi", category: "tunel")

    func log(_ line: String?) {
        logger.info("\(line ?? "", privacy: .public)")
    }
}
