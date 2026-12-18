import SwiftUI

// Ortak tasarım parçaları. Bu dosyayı hem iOS uygulaması hem de macOS
// uygulaması (mac/App) derler; platforma özel şey yalnızca Palette'tedir.

/// İkonla aynı üç renk.
enum Brand {
    static let purple = Color(red: 124 / 255, green: 92 / 255, blue: 255 / 255)
    static let blue = Color(red: 64 / 255, green: 132 / 255, blue: 246 / 255)
    static let teal = Color(red: 22 / 255, green: 200 / 255, blue: 176 / 255)
    static let gradient = LinearGradient(
        colors: [purple, blue, teal],
        startPoint: .topLeading,
        endPoint: .bottomTrailing
    )
}

/// Açık/koyu temayı izleyen sistem renkleri.
enum Palette {
    #if os(macOS)
    static let surface = Color(nsColor: .controlBackgroundColor)
    static let outline = Color(nsColor: .separatorColor)
    #else
    static let background = Color(uiColor: .systemGroupedBackground)
    static let surface = Color(uiColor: .secondarySystemGroupedBackground)
    static let outline = Color(uiColor: .separator)
    #endif
}

/// Uygulama ikonundaki işaret: sağ üstü açık halka ve ok. `progress` 0 iken
/// ok halkanın içinde durur, 1 iken açıklıktan dışarı çıkar. Ölçüler ikon
/// üreticisindeki (packaging/icon) 1024 birimlik tuvale göredir; işaret
/// çerçevenin ortadaki yaklaşık yarısını kaplar.
struct Mark: Shape {
    var progress: CGFloat

    var animatableData: CGFloat {
        get { progress }
        set { progress = newValue }
    }

    func path(in rect: CGRect) -> Path {
        let s = min(rect.width, rect.height) / 1024
        let d: CGFloat = 0.70710677
        let center = CGPoint(
            x: rect.midX - 8.7 * s * progress,
            y: rect.midY + 9 * s * progress
        )
        let tip = (140 + 210 * progress) * d * s
        let arm = (112 + 28 * progress) * s
        let tail = 110 * d * s
        let end = CGPoint(x: center.x + tip, y: center.y - tip)

        var line = Path()
        line.addArc(
            center: center,
            radius: 230 * s,
            startAngle: .degrees(5),
            endAngle: .degrees(265),
            clockwise: false
        )
        line.move(to: CGPoint(x: center.x - tail, y: center.y + tail))
        line.addLine(to: end)
        line.move(to: CGPoint(x: end.x - arm, y: end.y))
        line.addLine(to: end)
        line.addLine(to: CGPoint(x: end.x, y: end.y + arm))
        return line.strokedPath(
            StrokeStyle(lineWidth: 76 * s, lineCap: .round, lineJoin: .round)
        )
    }
}

/// Ortadaki büyük düğme. Açılınca renklenir, ok dışarı çıkar ve çevresine
/// dalgalar yayılır. Bütün ölçüler `diameter` ile orantılıdır.
struct PowerButton: View {
    let isOn: Bool
    var diameter: CGFloat = 168
    let action: () -> Void

    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let k = diameter / 168
        ZStack {
            Circle()
                .fill(
                    RadialGradient(
                        colors: [
                            Brand.blue.opacity(0.36),
                            Brand.purple.opacity(0.13),
                            Brand.purple.opacity(0),
                        ],
                        center: .center,
                        startRadius: 45 * k,
                        endRadius: 150 * k
                    )
                )
                .frame(width: 300 * k, height: 300 * k)
                .opacity(isOn ? 1 : 0)

            Circle()
                .stroke(Palette.outline, lineWidth: 1)
                .frame(width: 218 * k, height: 218 * k)
                .opacity(isOn ? 0 : 1)
            Circle()
                .stroke(Palette.outline.opacity(0.55), lineWidth: 1)
                .frame(width: 272 * k, height: 272 * k)
                .opacity(isOn ? 0 : 1)

            if isOn && !reduceMotion {
                Ripple(diameter: diameter, delay: 0)
                Ripple(diameter: diameter, delay: 1.4)
            }

            Button(action: action) {
                ZStack {
                    Circle()
                        .fill(Palette.surface)
                    Circle()
                        .strokeBorder(Palette.outline, lineWidth: 1.5)
                        .opacity(isOn ? 0 : 1)
                    Circle()
                        .fill(Brand.gradient)
                        .opacity(isOn ? 1 : 0)
                    Mark(progress: isOn ? 1 : 0)
                        .fill(isOn ? Color.white : Color.secondary)
                        .frame(width: 157 * k, height: 157 * k)
                }
                .frame(width: diameter, height: diameter)
                .contentShape(Circle())
            }
            .buttonStyle(PressScale())
            .accessibilityLabel(isOn ? "Kapat" : "Aç")
        }
        .frame(maxWidth: .infinity)
        .animation(.easeInOut(duration: 0.45), value: isOn)
    }
}

/// Düğmeden dışa doğru büyüyüp sönen tek bir dalga.
private struct Ripple: View {
    let diameter: CGFloat
    let delay: Double
    @State private var expanded = false

    var body: some View {
        Circle()
            .stroke(Brand.gradient, lineWidth: 1.25)
            .frame(width: diameter, height: diameter)
            .scaleEffect(expanded ? 1.76 : 1.06)
            .opacity(expanded ? 0 : 0.6)
            .onAppear {
                withAnimation(
                    .easeOut(duration: 2.8)
                        .repeatForever(autoreverses: false)
                        .delay(delay)
                ) {
                    expanded = true
                }
            }
    }
}

private struct PressScale: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed ? 0.95 : 1)
            .animation(.easeOut(duration: 0.14), value: configuration.isPressed)
    }
}

/// Durum satırı: açıkken yeşil nokta ve süre sayacı, kapalıyken ipucu.
struct StatusLine: View {
    let isOn: Bool
    let since: Date?
    let offHint: String

    var body: some View {
        Group {
            if isOn {
                HStack(spacing: 8) {
                    Circle()
                        .fill(Brand.teal)
                        .frame(width: 8, height: 8)
                    if let since {
                        Text("Bağlı \(Text(since, style: .timer))")
                    } else {
                        Text("Bağlı")
                    }
                }
                .monospacedDigit()
            } else {
                Text(offHint)
            }
        }
        .font(.subheadline)
        .foregroundStyle(.secondary)
    }
}

/// Kart: kapalıyken kısa açıklama, açıkken bu oturumda açılan siteler,
/// başlatılamadıysa hata.
struct StatusCard: View {
    let isOn: Bool
    let opened: [String]
    let error: String?
    let how: [String]

    private var title: String {
        if error != nil { return "BAŞLATILAMADI" }
        return isOn ? "AÇILAN SİTELER" : "NASIL KULLANILIR"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Text(title)
                    .font(.caption.weight(.semibold))
                    .tracking(1)
                    .foregroundStyle(error != nil ? Color.red : Color.secondary)
                Spacer()
                if isOn && !opened.isEmpty {
                    Text("\(opened.count)")
                        .font(.caption.weight(.semibold))
                        .monospacedDigit()
                        .foregroundStyle(.secondary)
                }
            }

            if let error {
                Text(error)
                    .font(.subheadline)
                    .fixedSize(horizontal: false, vertical: true)
            } else if !isOn {
                ForEach(how, id: \.self) { line in
                    HStack(alignment: .firstTextBaseline, spacing: 14) {
                        Circle()
                            .fill(Brand.gradient)
                            .frame(width: 8, height: 8)
                            .offset(y: -1)
                        Text(line)
                            .font(.subheadline)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            } else if opened.isEmpty {
                Text("Engelli bir siteye girildiğinde burada görünür.")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            } else {
                ForEach(opened, id: \.self) { site in
                    HStack(spacing: 14) {
                        Text(site.prefix(1).uppercased())
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(Brand.blue)
                            .frame(width: 36, height: 36)
                            .background(Circle().fill(Brand.blue.opacity(0.14)))
                        Text(site)
                            .font(.body.weight(.medium))
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(20)
        .background(
            RoundedRectangle(cornerRadius: 24, style: .continuous)
                .fill(Palette.surface)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 24, style: .continuous)
                .strokeBorder(Palette.outline.opacity(0.6), lineWidth: 1)
        )
        .animation(.easeInOut(duration: 0.25), value: opened)
    }
}
