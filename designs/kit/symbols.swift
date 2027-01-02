// Renders SF Symbols to PNG masks. Args: <out dir> <name>:<weight> ... Prints "<name>:<weight> <width em> <height em>" per symbol.
import AppKit

let weights: [String: NSFont.Weight] = [
  "regular": .regular, "medium": .medium, "semibold": .semibold, "bold": .bold, "heavy": .heavy, "light": .light,
]
let out = CommandLine.arguments[1]
var failed = false
for spec in CommandLine.arguments.dropFirst(2) {
  let parts = spec.split(separator: ":").map(String.init)
  guard let weight = weights[parts[1]],
    let base = NSImage(systemSymbolName: parts[0], accessibilityDescription: nil),
    let image = base.withSymbolConfiguration(.init(pointSize: 100, weight: weight))
  else {
    FileHandle.standardError.write("unknown SF Symbol or weight: \(spec)\n".data(using: .utf8)!)
    failed = true
    continue
  }
  let size = image.size
  let rep = NSBitmapImageRep(
    bitmapDataPlanes: nil, pixelsWide: Int(size.width * 2), pixelsHigh: Int(size.height * 2), bitsPerSample: 8,
    samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
  rep.size = size
  NSGraphicsContext.saveGraphicsState()
  NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
  image.draw(in: NSRect(origin: .zero, size: size))
  NSGraphicsContext.restoreGraphicsState()
  try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "\(out)/\(parts[0])-\(parts[1]).png"))
  print(spec, size.width / 100, size.height / 100)
}
exit(failed ? 1 : 0)
