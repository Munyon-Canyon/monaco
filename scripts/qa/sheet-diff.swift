// Compare pictures of the same screens and point at what changed.
//   sheet-diff <expected dir> <actual dir> <out dir>
// For each <name>.png in the actual dir: the share of 8 pt cells that differ from the expected one,
// and where. Writes <out>/<name>.png, expected beside actual with every difference boxed, for a
// changed screen. Exits 1 when a screen changed or has no expected picture.
import AppKit

let arguments = CommandLine.arguments
guard arguments.count == 4 else {
    print("usage: sheet-diff <expected dir> <actual dir> <out dir>")
    exit(2)
}
let (expectedDir, actualDir, outDir) = (
    URL(filePath: arguments[1]), URL(filePath: arguments[2]), URL(filePath: arguments[3])
)
let width = 402
let cell = 8
let tolerance = 3

struct Picture {
    let image: CGImage
    let height: Int
    let pixels: [UInt8]

    init?(_ url: URL) {
        guard let source = CGImageSourceCreateWithURL(url as CFURL, nil),
            let image = CGImageSourceCreateImageAtIndex(source, 0, nil)
        else { return nil }
        self.image = image
        height = image.height * width / image.width
        var bytes = [UInt8](repeating: 0, count: width * height * 4)
        let context = CGContext(
            data: &bytes, width: width, height: height, bitsPerComponent: 8, bytesPerRow: width * 4,
            space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
        context.interpolationQuality = .high
        context.draw(image, in: CGRect(x: 0, y: 0, width: width, height: height))
        pixels = bytes
    }
}

func changedCells(_ a: Picture, _ b: Picture) -> (cells: Set<[Int]>, total: Int) {
    let rows = (max(a.height, b.height) + cell - 1) / cell
    let columns = (width + cell - 1) / cell
    var changed: Set<[Int]> = []
    for row in 0..<rows {
        for column in 0..<columns {
            var off = 0
            for y in row * cell..<min((row + 1) * cell, max(a.height, b.height)) {
                guard y < a.height, y < b.height else {
                    off = cell
                    break
                }
                for x in column * cell..<min((column + 1) * cell, width) {
                    let i = (y * width + x) * 4
                    let delta = (0..<3).map { abs(Int(a.pixels[i + $0]) - Int(b.pixels[i + $0])) }.max()!
                    if delta > tolerance { off += 1 }
                }
            }
            if off >= 3 { changed.insert([row, column]) }
        }
    }
    return (changed, rows * columns)
}

func boxes(_ cells: Set<[Int]>) -> [CGRect] {
    var left = cells
    var found: [CGRect] = []
    while let first = left.first {
        var queue = [first]
        var box = CGRect(x: first[1] * cell, y: first[0] * cell, width: cell, height: cell)
        left.remove(first)
        while let at = queue.popLast() {
            box = box.union(CGRect(x: at[1] * cell, y: at[0] * cell, width: cell, height: cell))
            for row in at[0] - 2...at[0] + 2 {
                for column in at[1] - 2...at[1] + 2 where left.remove([row, column]) != nil {
                    queue.append([row, column])
                }
            }
        }
        found.append(box)
    }
    return found.sorted { $0.minY < $1.minY }
}

func writeSheet(_ a: Picture, _ b: Picture, _ boxes: [CGRect], to url: URL) throws {
    let height = max(a.height, b.height)
    let context = CGContext(
        data: nil, width: width * 2 + 16, height: height, bitsPerComponent: 8, bytesPerRow: 0,
        space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
    context.setStrokeColor(CGColor(red: 1, green: 0.1, blue: 0.6, alpha: 1))
    context.setLineWidth(2)
    for (index, picture) in [a, b].enumerated() {
        let x = index * (width + 16)
        context.draw(picture.image, in: CGRect(x: x, y: height - picture.height, width: width, height: picture.height))
        for box in boxes {
            context.stroke(box.offsetBy(dx: CGFloat(x), dy: CGFloat(height) - box.minY - box.maxY))
        }
    }
    let data = NSBitmapImageRep(cgImage: context.makeImage()!).representation(using: .png, properties: [:])!
    try data.write(to: url)
}

try FileManager.default.createDirectory(at: outDir, withIntermediateDirectories: true)
let names = try FileManager.default.contentsOfDirectory(atPath: actualDir.path)
    .filter { $0.hasSuffix(".png") }.sorted()
var bad = 0
for file in names {
    guard let actual = Picture(actualDir.appending(path: file)) else {
        print("\(file): unreadable")
        bad += 1
        continue
    }
    guard let expected = Picture(expectedDir.appending(path: file)) else {
        print("\(file.dropLast(4)): no expected picture")
        bad += 1
        continue
    }
    let (cells, total) = changedCells(expected, actual)
    guard !cells.isEmpty else {
        print("\(file.dropLast(4)): same")
        continue
    }
    bad += 1
    let regions = boxes(cells)
    try writeSheet(expected, actual, regions, to: outDir.appending(path: file))
    let places = regions.prefix(6).map { "\(Int($0.minX)),\(Int($0.minY)) \(Int($0.width))x\(Int($0.height))" }
    let share = String(format: "%.1f", 100 * Double(cells.count) / Double(total))
    print("\(file.dropLast(4)): \(share)% differs at \(places.joined(separator: " | "))")
}
print("sheet-diff: \(names.count) screens, \(bad) to look at")
exit(bad == 0 ? 0 : 1)
