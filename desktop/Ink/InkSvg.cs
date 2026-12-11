using System.Globalization;
using System.Text;
using System.Text.RegularExpressions;

namespace Homeschool;

public readonly record struct InkPoint(double X, double Y);

public sealed class InkStroke
{
    public string Id { get; set; } = "";
    public string Color { get; set; } = "#222222";
    public string Theme { get; set; } = "light";
    public double Width { get; set; } = InkSvg.StrokeWidthMm;
    public string Region { get; set; } = "";
    public bool Filled { get; set; }
    public double FillAlpha { get; set; } = 1;
    public List<InkPoint> Points { get; } = new();
}

public static class InkSvg
{
    public const double PageW = 279.4;
    public const double PageH = 215.9;
    public const double EpsMm = 0.03;
    public const double MinDist2 = 0.0009;
    public const double StrokeWidthMm = 0.1125;
    public static readonly double[] StrokeChoices = [0.05, 0.075, 0.1, 0.125, 0.15, 0.175, 0.2, 0.225, 0.25, 0.275, 0.3, 0.325, 0.35];
    public const int PointBatch = 48;
    public const double EraserMm = 2.5;

    public static string NewId() => "s" + Guid.NewGuid().ToString("N")[..16];

    public static List<InkStroke> Parse(string svg)
    {
        var list = new List<InkStroke>();
        if (string.IsNullOrWhiteSpace(svg)) return list;
        foreach (Match match in Regex.Matches(svg, "<path\\b[^>]*/?>", RegexOptions.IgnoreCase))
        {
            var tag = match.Value;
            var d = Attr(tag, "d");
            if (string.IsNullOrEmpty(d)) continue;
            var stroke = new InkStroke
            {
                Id = Attr(tag, "data-stroke"),
                Theme = Attr(tag, "data-theme"),
                Region = Attr(tag, "data-region"),
                Color = Attr(tag, "stroke"),
                Filled = Attr(tag, "fill") is { Length: > 0 } fill && !fill.Equals("none", StringComparison.OrdinalIgnoreCase),
            };
            if (stroke.Filled) stroke.Color = Attr(tag, "fill");
            if (double.TryParse(Attr(tag, "stroke-width"), NumberStyles.Float, CultureInfo.InvariantCulture, out var width))
                stroke.Width = width;
            if (double.TryParse(Attr(tag, "fill-opacity"), NumberStyles.Float, CultureInfo.InvariantCulture, out var alpha))
                stroke.FillAlpha = alpha;
            if (string.IsNullOrEmpty(stroke.Color)) stroke.Color = "#222222";
            foreach (var point in ReadPath(d)) stroke.Points.Add(point);
            if (stroke.Points.Count > 0) list.Add(stroke);
        }
        return list;
    }

    public static string Serialize(IEnumerable<InkStroke> strokes)
    {
        var sb = new StringBuilder();
        sb.Append("<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 ");
        sb.Append(PageW.ToString(CultureInfo.InvariantCulture)).Append(' ');
        sb.Append(PageH.ToString(CultureInfo.InvariantCulture)).Append("\">");
        foreach (var stroke in strokes) Append(sb, stroke);
        sb.Append("</svg>");
        return sb.ToString();
    }

    public static List<InkPoint> Simplify(IReadOnlyList<InkPoint> points, double eps)
    {
        if (points.Count < 3) return points.ToList();
        var keep = new bool[points.Count];
        keep[0] = true;
        keep[^1] = true;
        Mark(points, 0, points.Count - 1, eps * eps, keep);
        var list = new List<InkPoint>();
        for (var i = 0; i < points.Count; i++)
            if (keep[i]) list.Add(points[i]);
        return list;
    }

    public static bool Near(InkStroke stroke, IReadOnlyList<InkPoint> hits, double radius)
    {
        var r2 = radius * radius;
        foreach (var hit in hits)
        {
            foreach (var point in stroke.Points)
            {
                var dx = point.X - hit.X;
                var dy = point.Y - hit.Y;
                if (dx * dx + dy * dy <= r2) return true;
            }
        }
        return false;
    }

    public static string Seen(string hex, string theme, bool dark)
    {
        var now = dark ? "dark" : "light";
        if (string.IsNullOrEmpty(theme) || theme == now) return hex;
        return Flip(hex);
    }

    public static string Flip(string hex)
    {
        var (r, g, b) = Rgb(hex);
        var ir = 1 - r;
        var ig = 1 - g;
        var ib = 1 - b;
        var rr = Clamp(-0.574 * ir + 1.430 * ig + 0.144 * ib);
        var gg = Clamp(0.426 * ir + 0.430 * ig + 0.144 * ib);
        var bb = Clamp(0.426 * ir + 1.430 * ig - 0.856 * ib);
        return "#" + ToByte(rr).ToString("x2") + ToByte(gg).ToString("x2") + ToByte(bb).ToString("x2");
    }

    static void Append(StringBuilder sb, InkStroke stroke)
    {
        if (stroke.Points.Count == 0) return;
        var points = stroke.Points.Count > 2 ? Simplify(stroke.Points, EpsMm) : stroke.Points.ToList();
        sb.Append("<path d=\"");
        for (var i = 0; i < points.Count; i++)
        {
            sb.Append(i == 0 ? 'M' : 'L');
            sb.Append(Num(Math.Clamp(points[i].X, 0, PageW)));
            sb.Append(' ');
            sb.Append(Num(Math.Clamp(points[i].Y, 0, PageH)));
        }
        if (!stroke.Filled && points.Count == 1)
        {
            sb.Append('L');
            sb.Append(Num(Math.Clamp(points[0].X + 0.02, 0, PageW)));
            sb.Append(' ');
            sb.Append(Num(Math.Clamp(points[0].Y, 0, PageH)));
        }
        if (stroke.Filled) sb.Append('Z');
        sb.Append('"');
        if (stroke.Filled)
        {
            sb.Append(" fill=\"").Append(stroke.Color).Append('"');
            if (stroke.FillAlpha < 1)
                sb.Append(" fill-opacity=\"").Append(Num(stroke.FillAlpha)).Append('"');
            sb.Append(" stroke=\"none\"");
        }
        else
        {
            sb.Append(" fill=\"none\" stroke=\"").Append(stroke.Color.StartsWith('#') ? stroke.Color : "#" + stroke.Color).Append('"');
            sb.Append(" stroke-width=\"").Append(stroke.Width.ToString("0.000", CultureInfo.InvariantCulture)).Append('"');
            sb.Append(" stroke-linecap=\"round\" stroke-linejoin=\"round\"");
        }
        if (stroke.Region.Length > 0) sb.Append(" data-region=\"").Append(stroke.Region).Append('"');
        if (stroke.Id.Length > 0) sb.Append(" data-stroke=\"").Append(stroke.Id).Append('"');
        if (stroke.Theme is "dark" or "light") sb.Append(" data-theme=\"").Append(stroke.Theme).Append('"');
        sb.Append("/>");
    }

    static void Mark(IReadOnlyList<InkPoint> points, int a, int b, double eps2, bool[] keep)
    {
        var max = 0d;
        var index = -1;
        var ax = points[a].X;
        var ay = points[a].Y;
        var bx = points[b].X;
        var by = points[b].Y;
        var dx = bx - ax;
        var dy = by - ay;
        var len = dx * dx + dy * dy;
        for (var i = a + 1; i < b; i++)
        {
            double dist;
            if (len == 0)
            {
                var px = points[i].X - ax;
                var py = points[i].Y - ay;
                dist = px * px + py * py;
            }
            else
            {
                var t = Math.Clamp(((points[i].X - ax) * dx + (points[i].Y - ay) * dy) / len, 0, 1);
                var px = points[i].X - (ax + t * dx);
                var py = points[i].Y - (ay + t * dy);
                dist = px * px + py * py;
            }
            if (dist > max)
            {
                max = dist;
                index = i;
            }
        }
        if (index >= 0 && max > eps2)
        {
            keep[index] = true;
            Mark(points, a, index, eps2, keep);
            Mark(points, index, b, eps2, keep);
        }
    }

    static List<InkPoint> ReadPath(string d)
    {
        var list = new List<InkPoint>();
        var nums = new List<double>();
        var i = 0;
        while (i < d.Length)
        {
            var ch = d[i];
            if (ch is 'M' or 'L' or 'm' or 'l' or 'Z' or 'z')
            {
                i += 1;
                continue;
            }
            if (char.IsWhiteSpace(ch) || ch == ',')
            {
                i += 1;
                continue;
            }
            var start = i;
            if (ch is '+' or '-') i += 1;
            var dot = false;
            while (i < d.Length && (char.IsDigit(d[i]) || (d[i] == '.' && !dot)))
            {
                if (d[i] == '.') dot = true;
                i += 1;
            }
            if (i > start && double.TryParse(d[start..i], NumberStyles.Float, CultureInfo.InvariantCulture, out var value))
                nums.Add(value);
            else if (i == start)
                i += 1;
        }
        for (var n = 0; n + 1 < nums.Count; n += 2)
            list.Add(new InkPoint(nums[n], nums[n + 1]));
        return list;
    }

    static string Attr(string tag, string name)
    {
        var match = Regex.Match(tag, name + "\\s*=\\s*\"([^\"]*)\"", RegexOptions.IgnoreCase);
        return match.Success ? match.Groups[1].Value : "";
    }

    static string Num(double value)
    {
        var text = value.ToString("0.##", CultureInfo.InvariantCulture);
        return text is "" or "-0" ? "0" : text;
    }

    static (double R, double G, double B) Rgb(string hex)
    {
        var raw = hex.Trim().TrimStart('#');
        if (raw.Length == 3) raw = "" + raw[0] + raw[0] + raw[1] + raw[1] + raw[2] + raw[2];
        if (raw.Length < 6) return (0.2, 0.2, 0.2);
        var value = Convert.ToInt32(raw[..6], 16);
        return (((value >> 16) & 255) / 255d, ((value >> 8) & 255) / 255d, (value & 255) / 255d);
    }

    static double Clamp(double value) => Math.Clamp(value, 0, 1);
    static int ToByte(double value) => (int)Math.Round(value * 255);
}
