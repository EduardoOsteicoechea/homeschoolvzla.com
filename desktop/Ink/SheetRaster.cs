using System.IO;
using System.Text;
using System.Windows;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using SkiaSharp;
using Svg.Skia;

namespace Homeschool;

public static class SheetRaster
{
    static readonly SKSvg Svg = new();
    static string SvgText = "";

    public static ImageSource? Paper(string svg, int width)
    {
        var picture = Picture(svg);
        if (picture == null) return null;
        var (pixelW, pixelH) = Fit(InkSvg.PageW / InkSvg.PageH, width);
        return Draw(picture, 0, 0, InkSvg.PageW, InkSvg.PageH, pixelW, pixelH);
    }

    public static ImageSource? Region(string svg, double x, double y, double w, double h, int pixelWidth)
    {
        if (w <= 0 || h <= 0) return null;
        var picture = Picture(svg);
        if (picture == null) return null;
        var (pixelW, pixelH) = Fit(w / h, pixelWidth);
        return Draw(picture, x, y, w, h, pixelW, pixelH);
    }

    public static byte[]? PagePng(string background, IReadOnlyList<InkStroke> ink, bool dark)
    {
        return Render(background, ink, dark, 1200);
    }

    public static byte[]? RegionPng(string background, IReadOnlyList<InkStroke> ink, bool dark, double x, double y, double w, double h)
    {
        var page = Render(background, ink, dark, 1200);
        if (page == null) return null;
        var pageH = (int)(1200 * InkSvg.PageH / InkSvg.PageW);
        var left = (int)Math.Clamp(x / InkSvg.PageW * 1200, 0, 1199);
        var top = (int)Math.Clamp(y / InkSvg.PageH * pageH, 0, pageH - 1);
        var cropW = Math.Max(1, (int)(w / InkSvg.PageW * 1200));
        var cropH = Math.Max(1, (int)(h / InkSvg.PageH * pageH));
        if (left + cropW > 1200) cropW = 1200 - left;
        if (top + cropH > pageH) cropH = pageH - top;
        using var bitmap = SKBitmap.Decode(page);
        if (bitmap == null) return page;
        var subset = new SKBitmap(cropW, cropH);
        using (var canvas = new SKCanvas(subset))
        {
            canvas.DrawBitmap(bitmap, new SKRect(left, top, left + cropW, top + cropH), new SKRect(0, 0, cropW, cropH));
        }
        using var image = SKImage.FromBitmap(subset);
        using var data = image.Encode(SKEncodedImageFormat.Png, 90);
        subset.Dispose();
        return data.ToArray();
    }

    static ImageSource? Draw(SKPicture picture, double x, double y, double w, double h, int pixelW, int pixelH)
    {
        var cull = picture.CullRect;
        if (cull.Width < 1 || cull.Height < 1 || w <= 0 || h <= 0) return null;
        var info = new SKImageInfo(pixelW, pixelH, SKColorType.Bgra8888, SKAlphaType.Premul);
        using var surface = SKSurface.Create(info);
        if (surface == null) return null;
        var canvas = surface.Canvas;
        canvas.Clear(SKColors.White);
        var picPerMmX = cull.Width / InkSvg.PageW;
        var picPerMmY = cull.Height / InkSvg.PageH;
        canvas.Scale((float)(pixelW / (w * picPerMmX)), (float)(pixelH / (h * picPerMmY)));
        canvas.Translate((float)(-x * picPerMmX), (float)(-y * picPerMmY));
        canvas.DrawPicture(picture);
        using var image = surface.Snapshot();
        return Bitmap(image);
    }

    static (int W, int H) Fit(double aspect, int requestW)
    {
        var width = Math.Clamp(requestW, 1, 4096);
        var height = Math.Max(1, (int)Math.Round(width / Math.Max(aspect, 0.01)));
        if (height > 4096)
        {
            height = 4096;
            width = Math.Max(1, (int)Math.Round(height * aspect));
        }
        return (width, height);
    }

    static SKPicture? Picture(string svg)
    {
        if (string.IsNullOrWhiteSpace(svg) || !svg.Contains("<svg", StringComparison.OrdinalIgnoreCase))
            svg = Empty();
        if (SvgText == svg && Svg.Picture != null) return Svg.Picture;
        using var stream = new MemoryStream(Encoding.UTF8.GetBytes(svg));
        if (Svg.Load(stream) is not SKPicture picture) return null;
        SvgText = svg;
        return picture;
    }

    static byte[]? Render(string svg, IReadOnlyList<InkStroke>? ink, bool dark, int width)
    {
        var picture = Picture(svg);
        if (picture == null) return null;
        var height = Math.Max(1, (int)Math.Round(width * InkSvg.PageH / InkSvg.PageW));
        var info = new SKImageInfo(width, height, SKColorType.Bgra8888, SKAlphaType.Premul);
        using var surface = SKSurface.Create(info);
        if (surface == null) return null;
        var canvas = surface.Canvas;
        canvas.Clear(SKColors.White);
        var cull = picture.CullRect;
        if (cull.Width > 1 && cull.Height > 1)
            canvas.Scale(width / cull.Width, height / cull.Height);
        canvas.DrawPicture(picture);
        canvas.ResetMatrix();
        if (ink != null)
        {
            foreach (var stroke in ink)
            {
                if (stroke.Points.Count == 0) continue;
                var color = SKColor.Parse(InkSvg.Seen(stroke.Color, stroke.Theme, dark));
                using var paint = new SKPaint
                {
                    Color = color,
                    Style = stroke.Filled ? SKPaintStyle.Fill : SKPaintStyle.Stroke,
                    StrokeWidth = (float)(stroke.Width / InkSvg.PageW * width),
                    StrokeCap = SKStrokeCap.Round,
                    StrokeJoin = SKStrokeJoin.Round,
                    IsAntialias = true,
                };
                using var path = new SKPath();
                var first = Map(stroke.Points[0], width, height);
                path.MoveTo(first);
                for (var i = 1; i < stroke.Points.Count; i++)
                    path.LineTo(Map(stroke.Points[i], width, height));
                if (stroke.Filled) path.Close();
                canvas.DrawPath(path, paint);
            }
        }
        using var image = surface.Snapshot();
        using var data = image.Encode(SKEncodedImageFormat.Png, 90);
        return data.ToArray();
    }

    static SKPoint Map(InkPoint point, int width, int height) =>
        new((float)(point.X / InkSvg.PageW * width), (float)(point.Y / InkSvg.PageH * height));

    static string Empty() =>
        "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 279.4 215.9\"></svg>";

    static BitmapSource Bitmap(SKImage image)
    {
        var bmp = new WriteableBitmap(image.Width, image.Height, 96, 96, PixelFormats.Pbgra32, null);
        bmp.Lock();
        var info = new SKImageInfo(image.Width, image.Height, SKColorType.Bgra8888, SKAlphaType.Premul);
        using var pixmap = new SKPixmap(info, bmp.BackBuffer, bmp.BackBufferStride);
        image.ReadPixels(pixmap, 0, 0);
        bmp.AddDirtyRect(new Int32Rect(0, 0, image.Width, image.Height));
        bmp.Unlock();
        bmp.Freeze();
        return bmp;
    }

    public static BitmapSource? FromBytes(byte[]? bytes)
    {
        if (bytes == null || bytes.Length == 0) return null;
        try
        {
            using var bitmap = SKBitmap.Decode(bytes);
            if (bitmap != null)
            {
                var info = new SKImageInfo(bitmap.Width, bitmap.Height, SKColorType.Bgra8888, SKAlphaType.Premul);
                using var surface = SKSurface.Create(info);
                if (surface != null)
                {
                    surface.Canvas.Clear(SKColors.Transparent);
                    surface.Canvas.DrawBitmap(bitmap, 0, 0);
                    using var image = surface.Snapshot();
                    return Bitmap(image);
                }
            }
        }
        catch
        {
            // The WPF decoder below covers jpeg and png when Skia cannot.
        }
        try
        {
            using var stream = new MemoryStream(bytes, writable: false);
            var image = new BitmapImage();
            image.BeginInit();
            image.CacheOption = BitmapCacheOption.OnLoad;
            image.StreamSource = stream;
            image.EndInit();
            image.Freeze();
            return image;
        }
        catch
        {
            return null;
        }
    }

    public static BitmapSource Bitmap(byte[] png)
    {
        var image = new BitmapImage();
        using var stream = new MemoryStream(png);
        image.BeginInit();
        image.CacheOption = BitmapCacheOption.OnLoad;
        image.StreamSource = stream;
        image.EndInit();
        image.Freeze();
        return image;
    }
}
