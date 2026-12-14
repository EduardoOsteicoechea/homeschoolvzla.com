using System.Text.Json.Nodes;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;

namespace Homeschool;

public sealed class ClasesView : Grid, ILiveView, IPageTools
{
    readonly AppModel _model;
    readonly StackPanel _body = new();
    readonly ScrollViewer _scroll;
    readonly Dictionary<int, Task<JsonObject?>> _plans = new();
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
        _scroll = Chrome.Side(_body);
        Children.Add(_scroll);
        Unloaded += (_, _) => _pass++;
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
        _scroll.Content = _body;
        _scroll.ScrollToTop();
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
        // Una copia anterior a la publicación de S11 aún no contiene esas hojas.
        if (!_catalogAsked && (_week == 11 || _model.Store.ReadText(catalogFile) == null))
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
        if (pass != _pass) return;
        var progress = JsonRead.Object(_model.Store.ReadText(progressFile));
        _body.Children.Add(Crumbs());
        if (_model.Notice is "Este día no tiene hojas." or "Hojas guardadas en este equipo." or "Las hojas de este día ya están en este equipo." or "No se pudo descargar.")
        {
            _body.Children.Add(new TextBlock
            {
                Text = _model.Notice,
                Margin = new Thickness(0, 0, 0, 12),
                Opacity = 0.7,
            });
        }
        var row = new StackPanel { Orientation = Orientation.Horizontal };
        var catalog = JsonRead.Object(_model.Store.ReadText(_model.Store.Doc("homework", _model.StudentKey)));
        var byDay = Days(catalog);
        var first = (_week - 1) * 5 + 1;
        for (var day = first; day < first + 5; day++)
            row.Children.Add(DayCard(day, byDay.GetValueOrDefault(day), progress));
        _body.Children.Add(new ScrollViewer
        {
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
            Content = row,
        });
        if (first >= 51) _ = FillPlansAsync(first, pass, row, byDay, progress);
    }

    async Task<JsonObject?> ReadPlanAsync(int day)
    {
        var result = await _model.Api.GetAsync($"/eoschool/requirements/curriculum/day-sheets/d{day}.mppe-day.json");
        var doc = result.Ok ? JsonRead.Object(result.Body) : null;
        return doc?["sections"] is JsonArray ? doc : null;
    }

    async Task FillPlansAsync(int first, int pass, StackPanel row, Dictionary<int, JsonObject> days, JsonObject? progress)
    {
        for (var day = first; day < first + 5; day++)
        {
            if (!_plans.TryGetValue(day, out var load)) _plans[day] = load = ReadPlanAsync(day);
            var plan = await load;
            if (pass != _pass) return;
            if (plan == null) _plans.Remove(day);
            var index = day - first;
            row.Children.RemoveAt(index);
            row.Children.Insert(index, DayCard(day, days.GetValueOrDefault(day), progress, plan, loaded: true));
        }
    }

    UIElement DayCard(int day, JsonObject? row, JsonObject? progress, JsonObject? plan = null, bool loaded = false)
    {
        var card = new StackPanel { Width = 220 };
        var title = new StackPanel { Orientation = Orientation.Horizontal };
        var passed = string.CompareOrdinal(SchoolCalendar.DateOf(day), DateTime.Now.ToString("yyyy-MM-dd")) < 0;
        title.Children.Add(new TextBlock { Text = SchoolCalendar.DateOf(day), Opacity = passed ? 0.55 : 1, VerticalAlignment = VerticalAlignment.Center });
        title.Children.Add(new TextBlock { Text = day.ToString(), FontWeight = FontWeights.Bold, Margin = new Thickness(8, 0, 0, 0), VerticalAlignment = VerticalAlignment.Center });
        var copy = day;
        var known = Sections(row);
        if (day <= 55 || known.Count > 0)
            title.Children.Add(Chrome.Icon("\uE896", "Descargar el día", () => _model.DownloadDays(new[] { copy })));
        card.Children.Add(title);
        var topics = Sections(plan);
        if (day < 51 && known.Count == 0) card.Children.Add(Chrome.Note("Sin hoja"));
        if (day >= 51)
        {
            if (plan == null) card.Children.Add(Chrome.Note(loaded ? "No se pudo cargar el plan." : "Cargando…"));
            if (JsonRead.Str(plan, "dayKind") == "holiday") card.Children.Add(Chrome.Note(JsonRead.Str(plan, "title")));
            var phase = JsonRead.Str(plan, "phase");
            if (phase.Length > 0) card.Children.Add(Chrome.Note("Fase: " + phase));
            if (plan != null && topics.Count > 0)
                card.Children.Add(Chrome.Primary("Ver plan", () => ShowPlan(plan)));
        }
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
            var group = new StackPanel { Margin = new Thickness(0, 16, 0, 0) };
            group.Children.Add(button);
            var topic = JsonRead.Str(topics.GetValueOrDefault(id), "topicShort");
            if (topic.Length > 0)
            {
                var note = Chrome.Note(topic);
                note.Margin = new Thickness(0, 4, 0, 0);
                group.Children.Add(note);
            }
            card.Children.Add(group);
        }
        foreach (var (id, item) in topics)
        {
            if (known.ContainsKey(id)) continue;
            var topic = JsonRead.Str(item, "topicShort");
            card.Children.Add(Chrome.Note(JsonRead.Str(item, "label") + ": " + (topic.Length > 0 ? topic : JsonRead.Str(item, "learning"))));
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

    void ShowPlan(JsonObject plan)
    {
        var body = new StackPanel { Margin = new Thickness(16) };
        void Back()
        {
            _scroll.Content = _body;
            _scroll.ScrollToTop();
        }
        body.Children.Add(Crumbs(JsonRead.Str(plan, "title")));
        body.Children.Add(Chrome.Word("Volver a la semana", Back));
        var project = JsonRead.Str(plan, "weekProject");
        var phase = JsonRead.Str(plan, "phase");
        if (project.Length > 0) body.Children.Add(Chrome.Note("Proyecto de la semana: " + project));
        if (phase.Length > 0) body.Children.Add(Chrome.Note("Fase: " + phase));
        foreach (var item in Sections(plan).Values)
        {
            var title = JsonRead.Str(item, "label");
            var minutes = JsonRead.Int(item, "minutesEstimate");
            if (minutes > 0) title += $" · {minutes} min";
            var lines = new List<string>();
            foreach (var (key, label) in new[] { ("topicShort", "Tema"), ("objective", "Objetivo"), ("learning", "Aprendizaje"), ("canDo", "Al terminar") })
            {
                var text = JsonRead.Str(item, key);
                if (text.Length > 0) lines.Add(label + ": " + text);
            }
            foreach (var (key, label) in new[] { ("activities", "Actividades"), ("references", "Referencias") })
            {
                if (item[key] is not JsonArray { Count: > 0 } entries) continue;
                lines.Add(label);
                for (var index = 0; index < entries.Count; index++) lines.Add($"{index + 1}. {entries[index]}");
            }
            body.Children.Add(Chrome.Card(title, string.Join("\n", lines)));
        }
        body.Children.Add(Chrome.Word("Volver a la semana", Back));
        _scroll.Content = body;
        _scroll.ScrollToTop();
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

    StackPanel Crumbs(string? dayTitle = null)
    {
        var bar = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 8, 0, 16) };
        void Sep()
        {
            bar.Children.Add(new TextBlock
            {
                Text = "/",
                Margin = new Thickness(4, 8, 4, 0),
                VerticalAlignment = VerticalAlignment.Center,
                Opacity = 0.55,
            });
        }
        void Quiet(string text)
        {
            bar.Children.Add(new TextBlock
            {
                Text = text,
                FontSize = 16,
                Margin = new Thickness(0, 6, 0, 0),
                VerticalAlignment = VerticalAlignment.Center,
            });
        }
        void Here(string text)
        {
            bar.Children.Add(new TextBlock
            {
                Text = text,
                FontWeight = FontWeights.Bold,
                FontSize = 16,
                Margin = new Thickness(0, 6, 0, 0),
                VerticalAlignment = VerticalAlignment.Center,
            });
        }
        var student = StudentBar.Name(_model);
        if (DestRules.Allowed(Dest.Estudiantes, _model.Role))
            bar.Children.Add(Chrome.Word(student, () => _model.GoDest(Dest.Estudiantes), plain: true));
        else
            Quiet(student);
        Sep();
        Quiet("3er grado");
        Sep();
        if (dayTitle is { Length: > 0 })
        {
            bar.Children.Add(Chrome.Word("S" + _week, ShowWeekBody, plain: true));
            Sep();
            Here(dayTitle);
        }
        else
        {
            Here("S" + _week);
        }
        return bar;
    }

    void ShowWeekBody()
    {
        _scroll.Content = _body;
        _scroll.ScrollToTop();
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

    public static string Name(AppModel model)
    {
        var raw = model.Store.ReadText(model.Store.Doc("students", "list"));
        var list = JsonRead.Array(JsonRead.Object(raw), "students");
        if (list != null)
        {
            foreach (var node in list)
            {
                if (JsonRead.Str(node, "studentKey") != model.StudentKey) continue;
                var name = JsonRead.Str(node, "displayName");
                if (name.Length > 0) return name;
            }
        }
        return model.StudentKey.Length > 0 ? model.StudentKey : "Estudiante";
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
