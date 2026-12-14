using System.Globalization;
using System.Text;
using System.Text.Json.Nodes;

namespace Homeschool;

public static class JsonRead
{
    public static JsonObject? Object(string? raw)
    {
        if (string.IsNullOrWhiteSpace(raw)) return null;
        try { return JsonNode.Parse(raw) as JsonObject; }
        catch { return null; }
    }

    public static JsonArray? Array(JsonObject? obj, string key) => obj?[key] as JsonArray;

    public static string Str(JsonNode? node, string key)
    {
        if (node is not JsonObject obj || obj[key] == null) return "";
        try { return obj[key]!.GetValue<string>(); }
        catch { return obj[key]!.ToString().Trim('"'); }
    }

    public static int Int(JsonNode? node, string key, int fallback = 0)
    {
        if (node is not JsonObject obj || obj[key] == null) return fallback;
        try { return obj[key]!.GetValue<int>(); }
        catch
        {
            return int.TryParse(obj[key]!.ToString(), NumberStyles.Integer, CultureInfo.InvariantCulture, out var value)
                ? value
                : fallback;
        }
    }

    public static double Num(JsonNode? node, string key)
    {
        if (node is not JsonObject obj || obj[key] == null) return 0;
        try { return obj[key]!.GetValue<double>(); }
        catch
        {
            return double.TryParse(obj[key]!.ToString(), NumberStyles.Float, CultureInfo.InvariantCulture, out var value)
                ? value
                : 0;
        }
    }

    public static bool Bool(JsonNode? node, string key)
    {
        if (node is not JsonObject obj || obj[key] == null) return false;
        try { return obj[key]!.GetValue<bool>(); }
        catch { return false; }
    }
}

public static class SheetFiles
{
    public static string Dir(string student, string day, string section) =>
        "sheets/" + DeskStore.Safe(student) + "/" + DeskStore.Safe(day) + "/" + DeskStore.Safe(section);

    public static void Import(DeskStore store, string student, string day, string section, string json)
    {
        var obj = JsonRead.Object(json);
        var sheets = JsonRead.Array(obj, "sheets");
        if (sheets == null) return;
        var meta = new JsonArray();
        foreach (var node in sheets)
        {
            if (node is not JsonObject sheet) continue;
            var index = JsonRead.Int(sheet, "index", meta.Count + 1);
            if (index < 1) continue;
            var svg = JsonRead.Str(sheet, "backgroundSvg");
            if (svg.Contains("<svg", StringComparison.OrdinalIgnoreCase))
                store.WriteText(Dir(student, day, section) + "/background-" + index + ".svg", svg);
            var row = new JsonObject
            {
                ["index"] = index,
                ["kind"] = JsonRead.Str(sheet, "kind"),
                ["regions"] = sheet["regions"]?.DeepClone() ?? new JsonArray(),
            };
            meta.Add(row);
        }
        store.WriteText(Dir(student, day, section) + "/sheets-meta.json", meta.ToJsonString());
    }

    public static void KeepInks(DeskStore store, string student, string day, string section, string json)
    {
        if (JsonRead.Array(JsonRead.Object(json), "inks") is not JsonArray inks) return;
        foreach (var node in inks)
        {
            var index = JsonRead.Int(node, "index");
            var svg = JsonRead.Str(node, "svg");
            if (index < 1 || !svg.Contains("<path", StringComparison.OrdinalIgnoreCase)) continue;
            var local = Ink(store, student, day, section, index);
            if (PathCount(local) >= PathCount(svg)) continue;
            WriteInk(store, student, day, section, index, svg);
        }
    }

    static int PathCount(string svg)
    {
        var count = 0;
        var from = 0;
        while (true)
        {
            var at = svg.IndexOf("<path", from, StringComparison.OrdinalIgnoreCase);
            if (at < 0) return count;
            count += 1;
            from = at + 5;
        }
    }

    public static string Kind(DeskStore store, string student, string day, string section, int index)
    {
        var raw = store.ReadText(Dir(student, day, section) + "/sheets-meta.json");
        if (string.IsNullOrWhiteSpace(raw)) return "";
        try
        {
            if (JsonNode.Parse(raw) is not JsonArray rows) return "";
            foreach (var node in rows)
            {
                if (JsonRead.Int(node, "index") == index) return JsonRead.Str(node, "kind");
            }
        }
        catch
        {
            return "";
        }
        return "";
    }

    public static List<int> Indexes(DeskStore store, string student, string day, string section)
    {
        var list = new List<int>();
        var raw = store.ReadText(Dir(student, day, section) + "/sheets-meta.json");
        try
        {
            if (!string.IsNullOrWhiteSpace(raw) && JsonNode.Parse(raw) is JsonArray rows)
            {
                foreach (var node in rows)
                {
                    var index = JsonRead.Int(node, "index");
                    if (index > 0) list.Add(index);
                }
            }
        }
        catch
        {
            // Fall through to the files on disk.
        }
        if (list.Count > 0) return list.Distinct().OrderBy(n => n).ToList();
        var folder = store.Full(Dir(student, day, section));
        if (!Directory.Exists(folder)) return new List<int> { 1 };
        foreach (var file in Directory.GetFiles(folder, "background-*.svg"))
        {
            var name = Path.GetFileNameWithoutExtension(file);
            var dash = name.LastIndexOf('-');
            if (dash >= 0 && int.TryParse(name[(dash + 1)..], out var index)) list.Add(index);
        }
        return list.Count == 0 ? new List<int> { 1 } : list.Distinct().OrderBy(n => n).ToList();
    }

    public static List<int> ActivitySheets(DeskStore store, string student, string day, string section)
    {
        var list = new List<int>();
        var raw = store.ReadText(Dir(student, day, section) + "/sheets-meta.json");
        if (string.IsNullOrWhiteSpace(raw)) return list;
        try
        {
            if (JsonNode.Parse(raw) is not JsonArray rows) return list;
            foreach (var node in rows)
            {
                if (JsonRead.Str(node, "kind") != "actividad") continue;
                var index = JsonRead.Int(node, "index");
                if (index > 0) list.Add(index);
            }
        }
        catch
        {
            return list;
        }
        return list;
    }

    public static List<ActivityQuestion> Questions(DeskStore store, string student, string day, string section)
    {
        var list = new List<ActivityQuestion>();
        var raw = store.ReadText(Dir(student, day, section) + "/sheets-meta.json");
        if (string.IsNullOrWhiteSpace(raw)) return list;
        try
        {
            if (JsonNode.Parse(raw) is not JsonArray rows) return list;
            foreach (var node in rows)
            {
                if (JsonRead.Str(node, "kind") != "actividad") continue;
                var index = JsonRead.Int(node, "index");
                if (node is not JsonObject sheet) continue;
                if (sheet["regions"] is not JsonArray regions) continue;
                foreach (var region in regions)
                {
                    var w = JsonRead.Num(region, "w");
                    var h = JsonRead.Num(region, "h");
                    if (w <= 0 || h <= 0) continue;
                    var prompt = JsonRead.Num(region, "promptH");
                    list.Add(new ActivityQuestion(
                        index,
                        JsonRead.Str(region, "id"),
                        JsonRead.Num(region, "x"),
                        JsonRead.Num(region, "y"),
                        w,
                        h,
                        prompt > 0 ? prompt : h,
                        JsonRead.Num(region, "inkX"),
                        JsonRead.Num(region, "inkY"),
                        JsonRead.Num(region, "inkW"),
                        JsonRead.Num(region, "inkH")));
                }
            }
        }
        catch
        {
            return list;
        }
        return list;
    }

    public static string Background(DeskStore store, string student, string day, string section, int index) =>
        store.ReadText(Dir(student, day, section) + "/background-" + index + ".svg") ?? "";

    public static string Ink(DeskStore store, string student, string day, string section, int index) =>
        store.ReadText(Dir(student, day, section) + "/ink-" + index + ".svg") ?? "";

    public static void WriteInk(DeskStore store, string student, string day, string section, int index, string svg) =>
        store.WriteText(Dir(student, day, section) + "/ink-" + index + ".svg", svg);

    public static bool HasInk(DeskStore store, string student, string day, string section)
    {
        var folder = store.Full(Dir(student, day, section));
        if (!Directory.Exists(folder)) return false;
        foreach (var file in Directory.GetFiles(folder, "ink-*.svg"))
        {
            var text = File.ReadAllText(file);
            if (text.Contains("<path", StringComparison.OrdinalIgnoreCase)) return true;
        }
        return false;
    }

    public static string DayId(string day) =>
        day.StartsWith("d", StringComparison.Ordinal) ? day : "d" + day;

    public static void WriteEvidence(DeskStore store, string student, string day, string section, int slot, string name, byte[] bytes)
    {
        if (slot < 0 || slot > 5 || bytes == null || bytes.Length == 0) return;
        ClearEvidence(store, student, day, section, slot);
        var folder = store.Full(Dir(student, day, section));
        Directory.CreateDirectory(folder);
        File.WriteAllBytes(Path.Combine(folder, "evidence-" + slot + "-" + PhotoToken(name)), bytes);
    }

    public static (string Name, byte[]? Bytes) ReadEvidence(DeskStore store, string student, string day, string section, int slot)
    {
        var folder = store.Full(Dir(student, day, section));
        if (!Directory.Exists(folder)) return ("", null);
        var files = Directory.GetFiles(folder, "evidence-" + slot + "-*");
        if (files.Length == 0) return ("", null);
        var file = files[0];
        var prefix = "evidence-" + slot + "-";
        var name = Path.GetFileName(file);
        if (name.StartsWith(prefix, StringComparison.Ordinal)) name = name[prefix.Length..];
        return (name, File.ReadAllBytes(file));
    }

    public static void ClearEvidence(DeskStore store, string student, string day, string section, int slot)
    {
        var folder = store.Full(Dir(student, day, section));
        if (!Directory.Exists(folder)) return;
        foreach (var file in Directory.GetFiles(folder, "evidence-" + slot + "-*"))
            File.Delete(file);
    }

    static string PhotoToken(string name)
    {
        var text = new System.Text.StringBuilder();
        foreach (var c in name)
        {
            if (char.IsLetterOrDigit(c) || c is '.' or '-') text.Append(c);
        }
        var token = text.ToString();
        return token.Length == 0 ? "local" : token;
    }
}

public static class SchoolCalendar
{
    public static string DateOf(int day)
    {
        var plan = Math.Max(1, day);
        var cursor = plan >= 38 ? new DateTime(2026, 11, 25, 0, 0, 0, DateTimeKind.Utc) : new DateTime(2026, 9, 21, 0, 0, 0, DateTimeKind.Utc);
        var left = plan >= 38 ? plan - 38 : plan - 1;
        while (left > 0)
        {
            cursor = cursor.AddDays(1);
            if (cursor.DayOfWeek is not DayOfWeek.Saturday and not DayOfWeek.Sunday) left -= 1;
        }
        return cursor.ToString("yyyy-MM-dd", CultureInfo.InvariantCulture);
    }

    public static int CurrentWeek()
    {
        var today = DateTime.Now.ToString("yyyy-MM-dd", CultureInfo.InvariantCulture);
        var day = 1;
        while (day < 200 && string.CompareOrdinal(DateOf(day), today) < 0) day += 1;
        return Math.Clamp((day + 4) / 5, 1, 40);
    }

    public static int CurrentDay()
    {
        var today = DateTime.Now.ToString("yyyy-MM-dd", CultureInfo.InvariantCulture);
        var day = 1;
        var last = 1;
        while (day <= 200)
        {
            var date = DateOf(day);
            var order = string.CompareOrdinal(date, today);
            if (order == 0) return day;
            if (order > 0) return last;
            last = day;
            day += 1;
        }
        return last;
    }
}

public static class WeekTopic
{
    static readonly Dictionary<int, JsonObject?> Sheets = new();

    public static async Task<string> ForArea(SiteClient api, string area, CompareArea? comparison)
    {
        var groups = comparison?.Groups ?? Array.Empty<CompareGroup>();
        if (groups.Count == 0 || area.Length == 0) return "";
        foreach (var day in Days(SchoolCalendar.CurrentDay()))
        {
            var learning = await Learning(api, day, area);
            foreach (var part in Parts(learning))
            {
                var group = groups.FirstOrDefault(item => item.Rows.Any(row => Shares(part, row.Learning)));
                if (group != null) return group.Id;
            }
        }
        return "";
    }

    static IEnumerable<int> Days(int today)
    {
        yield return today;
        var week = Math.Clamp((today + 4) / 5, 1, 40);
        var start = (week - 1) * 5 + 1;
        var rest = new List<int>();
        for (var day = start; day < start + 5; day++)
            if (day != today) rest.Add(day);
        rest.Sort((a, b) =>
        {
            var byDistance = Math.Abs(a - today).CompareTo(Math.Abs(b - today));
            return byDistance != 0 ? byDistance : a.CompareTo(b);
        });
        foreach (var day in rest) yield return day;
    }

    static async Task<string> Learning(SiteClient api, int day, string area)
    {
        if (!Sheets.TryGetValue(day, out var doc))
        {
            var result = await api.GetAsync($"/eoschool/requirements/curriculum/day-sheets/d{day}.mppe-day.json");
            doc = result.Ok ? JsonRead.Object(result.Body) : null;
            if (doc?["sections"] is not JsonArray) doc = null;
            Sheets[day] = doc;
        }
        if (doc?["sections"] is not JsonArray sections) return "";
        foreach (var node in sections)
        {
            if (node is not JsonObject section || JsonRead.Str(section, "id") != area) continue;
            return JsonRead.Str(section, "learning");
        }
        return "";
    }

    static IEnumerable<string> Parts(string learning)
    {
        var whole = learning.Trim();
        if (whole.Length == 0) yield break;
        yield return whole;
        foreach (var part in whole.Split('·'))
        {
            var clean = part.Trim();
            if (clean.Length > 0 && clean != whole) yield return clean;
        }
    }

    static bool Shares(string a, string b)
    {
        var left = Fold(a);
        var right = Fold(b);
        if (left.Length == 0 || right.Length == 0) return false;
        if (left == right) return true;
        return left.Length >= 40 && right.Length >= 40 && (left.Contains(right, StringComparison.Ordinal) || right.Contains(left, StringComparison.Ordinal));
    }

    static string Fold(string value)
    {
        var chars = new List<char>();
        foreach (var c in value.Normalize(NormalizationForm.FormD))
        {
            if (CharUnicodeInfo.GetUnicodeCategory(c) == UnicodeCategory.NonSpacingMark) continue;
            if (char.IsLetterOrDigit(c))
            {
                chars.Add(char.ToLowerInvariant(c));
                continue;
            }
            if (chars.Count > 0 && chars[^1] != ' ') chars.Add(' ');
        }
        return new string(chars.ToArray()).Trim();
    }
}

public static class Subjects
{
    public static readonly (string Id, string Label)[] All =
    {
        ("bib", "Biblia"),
        ("len", "Prácticas del Lenguaje"),
        ("ide", "Identidad"),
        ("cie", "Ciencias Naturales"),
        ("mat", "Matemáticas"),
        ("eng", "Inglés"),
        ("ia", "Inteligencia artificial"),
    };

    public static string Label(string id) => All.FirstOrDefault(row => row.Id == id).Label is { Length: > 0 } label ? label : id;
}
