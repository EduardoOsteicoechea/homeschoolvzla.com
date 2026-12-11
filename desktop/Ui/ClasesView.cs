using System.Text.Json.Nodes;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;

namespace Homeschool;

public sealed class ClasesView : Grid, ILiveView, IPageTools
{
    readonly AppModel _model;
    readonly StackPanel _body = new();
    readonly Border _grade = new() { Visibility = Visibility.Collapsed, Background = new SolidColorBrush(Color.FromArgb(48, 0, 0, 0)) };
    int _week;
    bool _catalogAsked;
    bool _progressAsked;
    bool _studentsAsked;
    string _gradeKey = "";
    int _pass;

    public event Action? ToolsChanged;

    public ClasesView(AppModel model)
    {
        _model = model;
        _week = SchoolCalendar.CurrentWeek();
        var scroll = new ScrollViewer { Content = _body, VerticalScrollBarVisibility = ScrollBarVisibility.Auto, HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled };
        Children.Add(scroll);
        _grade.MouseLeftButtonDown += (_, e) =>
        {
            if (e.OriginalSource != _grade) return;
            CloseGrade();
        };
        Panel.SetZIndex(_grade, 5);
        Children.Add(_grade);
        Pull();
    }

    public void FillTools(Panel host)
    {
        host.Children.Clear();
        for (var number = 1; number <= 40; number++)
        {
            var week = number;
            host.Children.Add(Chrome.Word("s" + week, () => ShowWeek(week), on: week == _week, plain: true));
        }
    }

    public void FillCenter(Panel host) => host.Children.Clear();

    void ShowWeek(int week)
    {
        _week = week;
        Pull();
        ToolsChanged?.Invoke();
    }

    public void Pull()
    {
        var pass = ++_pass;
        if (_model.StudentKey.Length == 0 && StudentBar.OnlyKey(_model) is { } only)
            _model.ChooseStudent(only);
        if (pass != _pass) return;
        if (_week < 1) _week = SchoolCalendar.CurrentWeek();
        ActionLog.Write("clases", "week=" + _week + " student=" + (_model.StudentKey.Length == 0 ? "-" : _model.StudentKey));
        _body.Children.Clear();
        _body.Margin = new Thickness(16);
        var studentsFile = _model.Store.Doc("students", "list");
        if (!_studentsAsked && _model.Store.ReadText(studentsFile) == null)
        {
            _studentsAsked = true;
            _model.Pull("/api/eoschool/curriculum/students", new Dictionary<string, string>(), studentsFile);
        }
        if (_model.StudentKey.Length == 0) return;
        var catalogFile = _model.Store.Doc("homework", _model.StudentKey);
        if (!_catalogAsked && _model.Store.ReadText(catalogFile) == null)
        {
            _catalogAsked = true;
            _model.Pull("/api/eoschool/curriculum/homework", new Dictionary<string, string> { ["studentKey"] = _model.StudentKey }, catalogFile);
        }
        var progressFile = _model.Store.Doc("progress", _model.StudentKey);
        if (!_progressAsked)
        {
            _progressAsked = true;
            _model.Pull("/api/eoschool/curriculum/progress", new Dictionary<string, string> { ["studentKey"] = _model.StudentKey }, progressFile);
        }
        var progress = JsonRead.Object(_model.Store.ReadText(progressFile));
        _body.Children.Add(new TextBlock
        {
            Text = "L3er grado - S" + _week,
            Margin = new Thickness(0, 8, 0, 16),
            FontSize = 16,
        });
        var row = new StackPanel { Orientation = Orientation.Horizontal };
        var catalog = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("homework", _model.StudentKey)));
        var byDay = Days(catalog);
        var first = (_week - 1) * 5 + 1;
        for (var day = first; day < first + 5; day++)
            row.Children.Add(DayCard(day, byDay.TryGetValue(day, out var found) ? found : null, progress));
        _body.Children.Add(new ScrollViewer
        {
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
            Content = row,
        });
    }

    UIElement DayCard(int day, JsonObject? row, JsonObject? progress)
    {
        var card = new StackPanel { Width = 220 };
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
            if (!known.ContainsKey(id)) continue;
            var open = id;
            var key = "d" + copy + ":" + open;
            var read = GradeOf(progress, key);
            var line = new Grid { Margin = new Thickness(0, 8, 0, 0) };
            line.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            line.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            var name = new TextBlock
            {
                Text = label,
                VerticalAlignment = VerticalAlignment.Center,
                TextWrapping = TextWrapping.Wrap,
                Margin = new Thickness(8, 4, 8, 4),
            };
            var score = new Border
            {
                MinWidth = 36,
                Margin = new Thickness(0, 4, 4, 4),
                Padding = new Thickness(6, 2, 6, 2),
                BorderBrush = Brushes.Black,
                BorderThickness = new Thickness(1),
                Background = Brushes.White,
                VerticalAlignment = VerticalAlignment.Center,
                Child = new TextBlock
                {
                    Text = read.Score is int value ? value.ToString() : "",
                    HorizontalAlignment = HorizontalAlignment.Center,
                },
                ToolTip = "Ver la nota de " + label,
            };
            void ShowGrade() => OpenGrade(key, label, read);
            score.MouseEnter += (_, _) => ShowGrade();
            score.PreviewMouseLeftButtonDown += (_, e) =>
            {
                e.Handled = true;
                ShowGrade();
            };
            var button = new Button
            {
                Content = line,
                HorizontalAlignment = HorizontalAlignment.Stretch,
                HorizontalContentAlignment = HorizontalAlignment.Stretch,
                Background = Brushes.Transparent,
                BorderBrush = Brushes.Black,
                BorderThickness = new Thickness(1),
                Template = Chrome.Bare,
                ToolTip = label,
            };
            var idle = Brushes.Transparent;
            var hot = new SolidColorBrush(Color.FromRgb(232, 228, 220));
            button.MouseEnter += (_, _) => button.Background = hot;
            button.MouseLeave += (_, _) => button.Background = idle;
            button.Click += (_, _) => _model.OpenClass(_model.StudentKey, copy.ToString(), open, 1);
            line.Children.Add(name);
            Grid.SetColumn(score, 1);
            line.Children.Add(score);
            card.Children.Add(button);
        }
        return new Border
        {
            Child = card,
            BorderBrush = new SolidColorBrush(Color.FromRgb(200, 194, 180)),
            BorderThickness = new Thickness(1),
            Padding = new Thickness(8),
            Width = 240,
            Margin = new Thickness(0, 0, 16, 0),
        };
    }

    void DownloadDays(IReadOnlyList<int> days)
    {
        var catalog = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("homework", _model.StudentKey)));
        var byDay = Days(catalog);
        var pairs = new List<(string Day, string Section)>();
        foreach (var day in days)
        {
            if (!byDay.TryGetValue(day, out var row)) continue;
            foreach (var (id, section) in Sections(row))
            {
                if (InkMarks(section).Count > 0 || SheetFiles.HasInk(_model.Store, _model.StudentKey, day.ToString(), id))
                    continue;
                pairs.Add((day.ToString(), id));
            }
        }
        _model.AskBase(_model.StudentKey, pairs, false);
    }

    readonly record struct GradeRead(int? Score, string Summary, JsonArray? Items);

    static GradeRead GradeOf(JsonObject? progress, string key)
    {
        JsonObject? best = null;
        var bestN = int.MinValue;
        if (progress?["homeworkAttempts"] is JsonObject attempts && attempts[key] is JsonArray list)
        {
            foreach (var node in list)
            {
                if (node is not JsonObject attempt) continue;
                if (attempt["items"] is not JsonArray items || items.Count == 0) continue;
                var n = JsonRead.Int(attempt, "n");
                if (n < bestN) continue;
                bestN = n;
                best = attempt;
            }
        }
        JsonObject? record = null;
        if (progress?["activityRecords"] is JsonObject records) record = records[key] as JsonObject;
        int? score = null;
        if (best?["score"] != null) score = JsonRead.Int(best, "score");
        else if (progress?["activityScores"] is JsonObject scores && scores[key] != null) score = JsonRead.Int(scores, key);
        var summary = best != null ? JsonRead.Str(best, "summary") : JsonRead.Str(record, "summary");
        return new GradeRead(score, summary, best?["items"] as JsonArray ?? record?["items"] as JsonArray);
    }

    void OpenGrade(string key, string label, GradeRead read)
    {
        if (_grade.Visibility == Visibility.Visible && _gradeKey == key) return;
        _gradeKey = key;
        var body = new StackPanel { Margin = new Thickness(16) };
        var head = new DockPanel { LastChildFill = false };
        var title = new TextBlock
        {
            Text = label + (read.Score is int score ? " · " + score : ""),
            FontSize = 16,
            VerticalAlignment = VerticalAlignment.Center,
        };
        var close = Chrome.Word("Cerrar", CloseGrade, plain: true);
        DockPanel.SetDock(close, Dock.Right);
        head.Children.Add(close);
        head.Children.Add(title);
        body.Children.Add(head);
        body.Children.Add(new TextBlock
        {
            Text = read.Summary.Length > 0 ? read.Summary : "Este puntaje no tiene una explicación.",
            TextWrapping = TextWrapping.Wrap,
            Margin = new Thickness(0, 12, 0, 0),
        });
        if (read.Items != null)
        {
            foreach (var node in read.Items)
            {
                if (node is not JsonObject item) continue;
                var line = new TextBlock { TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 8, 0, 0) };
                var prompt = JsonRead.Str(item, "prompt");
                var answer = JsonRead.Str(item, "answer");
                line.Text = (prompt.Length > 0 ? prompt + " " : "") + (answer.Length > 0 ? answer : "En blanco");
                if (item["correct"] != null && !JsonRead.Bool(item, "correct"))
                {
                    var note = JsonRead.Str(item, "note");
                    if (note.Length > 0) line.Text += " " + note;
                }
                body.Children.Add(line);
            }
        }
        var dialog = new Border
        {
            Background = Brushes.White,
            Padding = new Thickness(8),
            MaxWidth = 480,
            HorizontalAlignment = HorizontalAlignment.Center,
            VerticalAlignment = VerticalAlignment.Center,
            Child = new ScrollViewer { Content = body, VerticalScrollBarVisibility = ScrollBarVisibility.Auto, MaxHeight = 480 },
        };
        _grade.Child = dialog;
        _grade.Visibility = Visibility.Visible;
    }

    void CloseGrade()
    {
        _gradeKey = "";
        _grade.Child = null;
        _grade.Visibility = Visibility.Collapsed;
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
