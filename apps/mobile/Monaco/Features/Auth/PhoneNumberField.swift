import MonacoCore
import SwiftUI

struct PhoneNumberField: View {
    @Binding var number: String
    @Binding var country: DialCountry
    let isFocused: Bool
    var isInvalid = false
    let identifier: String
    let focus: () -> Void

    private static let countries = DialCountry.listed()
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let layout =
            dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: MonacoTheme.Space.s))
            : AnyLayout(HStackLayout(spacing: MonacoTheme.Space.s))
        layout {
            countryMenu
            HStack(spacing: MonacoTheme.Space.s) {
                TextField(
                    LinkCopy.phonePrompt, text: $number,
                    prompt: Text(LinkCopy.phonePrompt).foregroundStyle(MonacoTheme.secondaryText)
                )
                .keyboardType(.phonePad)
                .textContentType(.telephoneNumber)
                .accessibilityIdentifier(identifier)
                if !number.isEmpty {
                    MonacoClearButton { number = "" }
                }
            }
            .monacoLargeField(isFocused: isFocused, isInvalid: isInvalid, focus: focus)
        }
        .onChange(of: number, initial: true) { _, typed in
            country = country.following(typed)
            if let parsed = country.number(typed), parsed.isNorthAmerican, parsed.displayValue != typed {
                number = parsed.displayValue
            }
        }
        .onChange(of: country) { _, picked in number = picked.adopting(number) }
    }

    private var countryMenu: some View {
        Menu {
            Picker("Country", selection: $country) {
                ForEach(Self.countries) { country in
                    Text("\(country.flag) \(country.name()) +\(country.code)").tag(country)
                }
            }
        } label: {
            HStack(spacing: MonacoTheme.Space.titleGap) {
                Text("\(country.flag) +\(country.code)")
                Image(systemName: "chevron.down").font(MonacoTheme.Typo.tab.bold())
            }
            .font(MonacoTheme.Typo.button)
            .foregroundStyle(MonacoTheme.ink)
            .lineLimit(1)
            .padding(.horizontal, MonacoTheme.Space.gutter)
            .frame(minHeight: MonacoFieldChrome.largeHeight)
            .monacoMaterial(.glass, in: .monacoPill)
            .contentShape(Rectangle())
        }
        .buttonStyle(.monacoPlain)
        .fixedSize()
        .accessibilityLabel("Country")
        .accessibilityValue("\(country.name()), +\(country.code)")
        .accessibilityIdentifier("phone-country")
    }
}

#Preview {
    @Previewable @State var number = "5551234567"
    @Previewable @State var country = DialCountry.unitedStates
    PhoneNumberField(number: $number, country: $country, isFocused: true, identifier: "preview", focus: {})
        .padding()
        .monacoCanvas()
}
