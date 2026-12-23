import SwiftUI

/// Mac ağ ayarı için yönetici izni istediğinde durum kartının yerine çıkar.
struct AccessCard: View {
    let busy: Bool
    let error: String?
    let grant: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("İZİN GEREKİYOR")
                .font(.caption.weight(.semibold))
                .tracking(1)
                .foregroundStyle(.secondary)

            Text(error ?? "Bu Mac, ağ ayarını değiştirmek için yönetici parolası istiyor. Bir kez izin vermen yeterli, bir daha sorulmaz.")
                .font(.subheadline)
                .foregroundStyle(error == nil ? Color.primary : Color.red)
                .fixedSize(horizontal: false, vertical: true)

            Button(action: grant) {
                Text(busy ? "Bekleniyor" : error == nil ? "İzin ver" : "Tekrar dene")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.white)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 10)
                    .background(Capsule().fill(Brand.gradient))
            }
            .buttonStyle(.plain)
            .disabled(busy)
            .opacity(busy ? 0.6 : 1)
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
    }
}
