import AppKit

// Package the site's transparent PNG at the native icon sizes without cropping.
let mascot = NSImage(contentsOfFile:"branding/poepsik.png")!
func png(_ n: Int) -> Data {
    let bitmap = NSBitmapImageRep(bitmapDataPlanes:nil,pixelsWide:n,pixelsHigh:n,bitsPerSample:8,
        samplesPerPixel:4,hasAlpha:true,isPlanar:false,colorSpaceName:.deviceRGB,bytesPerRow:0,bitsPerPixel:0)!
    let ctx = NSGraphicsContext(bitmapImageRep:bitmap)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = ctx
    ctx.imageInterpolation = .high
    let h = CGFloat(n), w = h * mascot.size.width / mascot.size.height
    mascot.draw(in:NSRect(x:(h-w)/2,y:0,width:w,height:h))
    NSGraphicsContext.restoreGraphicsState()
    return bitmap.representation(using:.png,properties:[:])!
}
for n in [16,32,128,256,512] {
    for scale in [1,2] {
        let suffix = scale==1 ? "" : "@2x"
        try png(n*scale).write(to:URL(fileURLWithPath:"release/Poepsik.iconset/icon_\(n)x\(n)\(suffix).png"))
    }
}
let sizes=[16,32,48,64,128,256]
var header = Data([0,0,1,0,UInt8(sizes.count),0]), images = Data()
func field(_ value:Int) {
    var v = UInt32(value).littleEndian
    withUnsafeBytes(of:&v){header.append(contentsOf:$0)}
}
for n in sizes {
    let pic=png(n), size=UInt8(n%256)
    header.append(contentsOf:[size,size,0,0,1,0,32,0])
    field(pic.count)
    field(6+16*sizes.count+images.count)
    images.append(pic)
}
try (header+images).write(to:URL(fileURLWithPath:"release/Poepsik.ico"))
