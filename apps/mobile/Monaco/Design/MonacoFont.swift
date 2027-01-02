import SwiftUI
import UIKit

extension Font {
    static func monaco(_ size: CGFloat, relativeTo style: Font.TextStyle) -> Font {
        .custom(MonacoTheme.fontFamily, size: size, relativeTo: style)
    }

    static func monaco(fixed size: CGFloat) -> Font {
        .custom(MonacoTheme.fontFamily, fixedSize: size)
    }
}

extension UIFont {
    static func monaco(_ size: CGFloat, weight: UIFont.Weight) -> UIFont {
        let traits: [UIFontDescriptor.TraitKey: Any] = [.weight: weight]
        return UIFont(
            descriptor: UIFontDescriptor(fontAttributes: [.family: MonacoTheme.fontFamily, .traits: traits]),
            size: size)
    }
}
