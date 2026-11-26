// Draws the Remote Runner icon: blue rounded square, ">_" prompt and a download badge.
// Usage: swift tools/icon/icon.swift <out.png> <size>
import Foundation
import CoreGraphics
import ImageIO
import UniformTypeIdentifiers

let out = CommandLine.arguments[1]
let size = Int(CommandLine.arguments[2])!
let cs = CGColorSpaceCreateDeviceRGB()
let ctx = CGContext(data: nil, width: size, height: size, bitsPerComponent: 8, bytesPerRow: 0, space: cs,
                    bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
let s = CGFloat(size) / 256.0
ctx.translateBy(x: 0, y: CGFloat(size)); ctx.scaleBy(x: s, y: -s)  // top-left origin, 256 units
ctx.setShouldAntialias(true)
func rgb(_ r: CGFloat, _ g: CGFloat, _ b: CGFloat, _ a: CGFloat = 1) -> CGColor { CGColor(colorSpace: cs, components: [r/255, g/255, b/255, a])! }

// Background
let bg = CGPath(roundedRect: CGRect(x: 8, y: 8, width: 240, height: 240), cornerWidth: 54, cornerHeight: 54, transform: nil)
ctx.saveGState(); ctx.addPath(bg); ctx.clip()
let grad = CGGradient(colorsSpace: cs, colors: [rgb(64, 132, 255), rgb(29, 66, 196)] as CFArray, locations: [0, 1])!
ctx.drawLinearGradient(grad, start: CGPoint(x: 20, y: 8), end: CGPoint(x: 236, y: 248), options: [])
ctx.restoreGState()

// ">_" prompt
ctx.setStrokeColor(rgb(255, 255, 255)); ctx.setLineCap(.round); ctx.setLineJoin(.round); ctx.setLineWidth(22)
ctx.move(to: CGPoint(x: 58, y: 66)); ctx.addLine(to: CGPoint(x: 104, y: 102)); ctx.addLine(to: CGPoint(x: 58, y: 138)); ctx.strokePath()
ctx.move(to: CGPoint(x: 120, y: 138)); ctx.addLine(to: CGPoint(x: 150, y: 138)); ctx.strokePath()

// Download badge
let c = CGPoint(x: 186, y: 186), r: CGFloat = 46
ctx.setFillColor(rgb(16, 40, 130, 0.35)); ctx.fillEllipse(in: CGRect(x: c.x - r - 4, y: c.y - r - 2, width: 2 * r + 8, height: 2 * r + 8))
ctx.setFillColor(rgb(255, 255, 255)); ctx.fillEllipse(in: CGRect(x: c.x - r, y: c.y - r, width: 2 * r, height: 2 * r))
ctx.setStrokeColor(rgb(29, 66, 196)); ctx.setLineWidth(13)
ctx.move(to: CGPoint(x: c.x, y: c.y - 26)); ctx.addLine(to: CGPoint(x: c.x, y: c.y + 12)); ctx.strokePath()
ctx.move(to: CGPoint(x: c.x - 18, y: c.y - 4)); ctx.addLine(to: CGPoint(x: c.x, y: c.y + 14)); ctx.addLine(to: CGPoint(x: c.x + 18, y: c.y - 4)); ctx.strokePath()
ctx.move(to: CGPoint(x: c.x - 22, y: c.y + 28)); ctx.addLine(to: CGPoint(x: c.x + 22, y: c.y + 28)); ctx.strokePath()

let img = ctx.makeImage()!
let dest = CGImageDestinationCreateWithURL(URL(fileURLWithPath: out) as CFURL, UTType.png.identifier as CFString, 1, nil)!
CGImageDestinationAddImage(dest, img, nil)
guard CGImageDestinationFinalize(dest) else { fatalError("png yazılamadı") }
print("ok \(out) \(size)x\(size)")
