using System.Text.Json.Nodes;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;

namespace Homeschool;

public sealed class ClasesView : DockPanel, ILiveView
{
    readonly AppModel _model;
    readonly StackPanel _body = new();
    int _week;
    bool _catalogAsked;
    int _pass;

    public ClasesView(AppModel model)
    {
        _model = model;
        _week = SchoolCalendar.CurrentWeek();
        var scroll = new ScrollViewer { Content = _body, VerticalScrollBarVisibility = ScrollBarVisibility.Auto };
        Children.Add(scroll);
        Pull();
    }

    public void Pull()
    {
        var pass = ++_pass;
        if (_model.StudentKey.Length == 0 && StudentBar.OnlyKey(_model) is { } only)
            _model.ChooseStudent(only);
        if (pass != _pass) return;
        ActionLog.Write("clases", "week=" + _week + " student=" + (_model.StudentKey.Length == 0 ? "-" : _model.StudentKey));
        _body.Children.Clear();
        _body.Margin = new Thickness(12);
        _body.Children.Add(Chrome.Word("Descargar alumnos", () =>
            _model.Pull("/api/eoschool/curriculum/students", new Dictionary<string, string>(), _model.Store.Doc("students", "list")), !_model.Busy));
        _body.Children.Add(StudentBar.Build(_model));
        if (_model.StudentKey.Length == 0)
        {
            _body.Children.Add(Chrome.Note(StudentBar.HasAny(_model) ? "Elige un alumno." : "Descarga la lista de alumnos."));
            return;
        }
        var catalogFile = _model.Store.Doc("homework", _model.StudentKey);
        if (!_catalogAsked && _model.Store.ReadText(catalogFile) == null)
        {
            _catalogAsked = true;
            _model.Pull("/api/eoschool/curriculum/homework", new Dictionary<string, string> { ["studentKey"] = _model.StudentKey }, catalogFile);
        }
        var head = new StackPanel { Orientation = Orientation.Horizontal };
        if (_week > 0)
            head.Children.Add(Chrome.Icon("\uE72B", "Semanas", () => { _week = 0; Pull(); }));
        head.Children.Add(new TextBlock
        {
            Text = _week > 0 ? "L3er grado - S" + _week : "Semanas",
            VerticalAlignment = VerticalAlignment.Center,
            Margin = new Thickness(8, 0, 8, 0),
            FontSize = 16,
        });
        head.Children.Add(Chrome.Icon("\uE896", "Descargar días", () =>
            _model.Pull("/api/eoschool/curriculum/homework", new Dictionary<string, string> { ["studentKey"] = _model.StudentKey }, _model.Store.Doc("homework", _model.StudentKey))));
        head.Children.Add(Chrome.Icon("\uE896", _week == 0 ? "Descargar 3er grado" : "Descargar la semana", DownloadScope));
        _body.Children.Add(head);
        if (_model.ConfirmBase)
        {
            var ask = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 8, 0, 0) };
            ask.Children.Add(new TextBlock { Text = "Esta clase ya tiene respuestas. Actualizar el PDF base puede descuadrarlas.", VerticalAlignment = VerticalAlignment.Center, TextWrapping = TextWrapping.Wrap, MaxWidth = 480 });
            ask.Children.Add(Chrome.Word("Actualizar", _model.ConfirmBaseDownload));
            ask.Children.Add(Chrome.Word("Cancelar", _model.CancelBase));
            _body.Children.Add(ask);
        }
        if (_week == 0)
        {
            var wrap = new WrapPanel { Margin = new Thickness(0, 8, 0, 0) };
            for (var number = 1; number <= 40; number++)
            {
                var week = number;
                var button = Chrome.Word("s" + week, () => { _week = week; Pull(); });
                if (week == SchoolCalendar.CurrentWeek()) button.FontWeight = FontWeights.Bold;
                wrap.Children.Add(button);
            }
            _body.Children.Add(wrap);
            return;
        }
        var row = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 8, 0, 0) };
        var catalog = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("homework", _model.StudentKey)));
        var byDay = Days(catalog);
        var first = (_week - 1) * 5 + 1;
        for (var day = first; day < first + 5; day++)
            row.Children.Add(DayCard(day, byDay.TryGetValue(day, out var found) ? found : null));
        _body.Children.Add(new ScrollViewer
        {
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
            Content = row,
        });
    }

    UIElement DayCard(int day, JsonObject? row)
    {
        var card = new StackPanel { Width = 220, Margin = new Thickness(0, 0, 8, 0) };
        var title = new StackPanel { Orientation = Orientation.Horizontal };
        var passed = string.CompareOrdinal(SchoolCalendar.DateOf(day), DateTime.Now.ToString("yyyy-MM-dd")) < 0;
        title.Children.Add(new TextBlock { Text = SchoolCalendar.DateOf(day), Opacity = passed ? 0.55 : 1, VerticalAlignment = VerticalAlignment.Center });
        title.Children.Add(new TextBlock { Text = day.ToString(), FontWeight = FontWeights.Bold, Margin = new Thickness(8, 0, 0, 0), VerticalAlignment = VerticalAlignment.Center });
        var copy = day;
        title.Children.Add(Chrome.Icon("\uE896", "Descargar el día", () => DownloadDays(new[] { copy })));
        card.Children.Add(title);
        var known = Sections(row);
        if (known.Count == 0) card.Children.Add(Chrome.Note("Sin hoja"));
        foreach (var (id, label) in Subjects.All)
        {
            if (!known.TryGetValue(id, out var section)) continue;
            var count = JsonRead.Int(section, "sheets");
            var line = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 6, 0, 0) };
            var open = id;
            line.Children.Add(Chrome.Word(label, () => _model.OpenClass(_model.StudentKey, copy.ToString(), open, 1), !_model.Busy));
            var ink = InkMarks(section);
            for (var page = 1; page <= Math.Max(1, count); page++)
            {
                var mark = page;
                var dot = new Button
                {
                    Content = mark.ToString(),
                    Width = 28,
                    Height = 28,
                    Margin = new Thickness(4, 0, 0, 0),
                    Background = ink.Contains(mark) ? Brushes.Black : Brushes.Transparent,
                    Foreground = ink.Contains(mark) ? Brushes.White : Brushes.Black,
                    ToolTip = "Hoja " + mark,
                };
                dot.Click += (_, _) => _model.OpenClass(_model.StudentKey, copy.ToString(), open, mark);
                line.Children.Add(dot);
            }
            card.Children.Add(line);
        }
        return new Border
        {
            Child = card,
            BorderBrush = new SolidColorBrush(Color.FromRgb(200, 194, 180)),
            BorderThickness = new Thickness(1),
            Padding = new Thickness(8),
            Width = 240,
        };
    }

    void DownloadScope()
    {
        if (_week == 0)
        {
            var catalog = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("homework", _model.StudentKey)));
            DownloadDays(Days(catalog).Keys.ToList());
            return;
        }
        var first = (_week - 1) * 5 + 1;
        DownloadDays(Enumerable.Range(first, 5).ToList());
    }

    void DownloadDays(IReadOnlyList<int> days)
    {
        var catalog = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("homework", _model.StudentKey)));
        var byDay = Days(catalog);
        var pairs = new List<(string Day, string Section)>();
        var inked = false;
        foreach (var day in days)
        {
            if (!byDay.TryGetValue(day, out var row)) continue;
            foreach (var (id, section) in Sections(row))
            {
                pairs.Add((day.ToString(), id));
                if (InkMarks(section).Count > 0 || SheetFiles.HasInk(_model.Store, _model.StudentKey, day.ToString(), id))
                    inked = true;
            }
        }
        _model.AskBase(_model.StudentKey, pairs, inked);
    }

    static Dictionary<int, JsonObject> Days(JsonObject? catalog)
    {
        var map = new Dictionary<int, JsonObject>();
        if (JsonRead.Array(catalog, "days") is not JsonArray days) return map;
        foreach (var node in days)
        {
            var day = JsonRead.Int(node, "planDay");
            if (node is JsonObject obj && day > 0) map[day] = obj;
        }
        return map;
    }

    static Dictionary<string, JsonObject> Sections(JsonObject? row)
    {
        var map = new Dictionary<string, JsonObject>();
        if (row?["sections"] is not JsonArray sections) return map;
        foreach (var node in sections)
        {
            var id = JsonRead.Str(node, "id");
            if (node is JsonObject obj && id.Length > 0) map[id] = obj;
        }
        return map;
    }

    static HashSet<int> InkMarks(JsonObject section)
    {
        var set = new HashSet<int>();
        if (section["ink"] is not JsonArray marks) return set;
        foreach (var mark in marks)
        {
            if (int.TryParse(mark?.ToString(), out var page)) set.Add(page);
        }
        return set;
    }
}

public static class StudentBar
{
    public static UIElement Build(AppModel model)
    {
        var wrap = new WrapPanel { Margin = new Thickness(0, 8, 0, 8) };
        var raw = model.Store.ReadText(model.Store.Doc("students", "list"));
        var list = JsonRead.Array(JsonRead.Object(raw), "students");
        if (list == null) return wrap;
        foreach (var node in list)
        {
            var key = JsonRead.Str(node, "studentKey");
            if (key.Length == 0) continue;
            var name = JsonRead.Str(node, "displayName");
            if (name.Length == 0) name = key;
            var chosen = key == model.StudentKey;
            var button = Chrome.Word(name, () => model.ChooseStudent(key));
            if (chosen) button.FontWeight = FontWeights.Bold;
            wrap.Children.Add(button);
        }
        return wrap;
    }

    public static bool HasAny(AppModel model) => Keys(model).Count > 0;

    public static string? OnlyKey(AppModel model)
    {
        var keys = Keys(model);
        return keys.Count == 1 ? keys[0] : null;
    }

    static List<string> Keys(AppModel model)
    {
        var keys = new List<string>();
        var list = JsonRead.Array(JsonRead.Object(model.Store.ReadText(model.Store.Doc("students", "list"))), "students");
        if (list == null) return keys;
        foreach (var node in list)
        {
            var key = JsonRead.Str(node, "studentKey");
            if (key.Length > 0) keys.Add(key);
        }
        return keys;
    }
}
