using System.Globalization;
using System.Text;
using System.Text.Json.Nodes;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using Microsoft.Win32;

namespace Homeschool;

public sealed class PreparacionView : DockPanel, ILiveView, IPageTools
{
    readonly AppModel _model;
    readonly ComboBox _days = new() { MinWidth = 72, MinHeight = 32, Margin = new Thickness(0, 4, 8, 0) };
    readonly ComboBox _subjects = new() { MinWidth = 160, MinHeight = 32, Margin = new Thickness(0, 4, 8, 0) };
    readonly TextBlock _readout = new() { Margin = new Thickness(12, 4, 12, 4), FontSize = 16 };
    readonly LayoutBoard _board = new();
    readonly Button _gridButton;
    readonly Button _drawButton;
    bool _ready;
    bool _grid;
    bool _draw;
    int _load;

    public event Action? ToolsChanged;

    public PreparacionView(AppModel model)
    {
        _model = model;
        var row = new StackPanel { Orientation = Orientation.Horizontal };
        row.Children.Add(Label("Día"));
        foreach (var day in new[] { 49, 51, 52, 53, 54, 55 }) _days.Items.Add(day);
        _days.SelectedIndex = 1;
        _days.MaxHeight = 40;
        row.Children.Add(_days);
        row.Children.Add(Label("Materia"));
        foreach (var (id, label) in Subjects.All)
            _subjects.Items.Add(new ComboBoxItem { Content = label, Tag = id });
        foreach (ComboBoxItem item in _subjects.Items)
        {
            if (item.Tag as string == "len") _subjects.SelectedItem = item;
        }
        _subjects.MaxHeight = 40;
        row.Children.Add(_subjects);
        _gridButton = Tool("Ver cuadrícula", ToggleGrid);
        row.Children.Add(_gridButton);
        row.Children.Add(Tool("Agregar rectángulo", AddBox));
        row.Children.Add(Tool("Agregar imagen", AddImage));
        row.Children.Add(Tool("Guardar", Save));
        var scroll = new ScrollViewer
        {
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
            VerticalAlignment = VerticalAlignment.Top,
            Height = 44,
            Margin = new Thickness(25, 25, 25, 0),
            Content = row,
        };
        DockPanel.SetDock(scroll, Dock.Top);
        DockPanel.SetDock(_readout, Dock.Top);
        var rail = new StackPanel { Width = Chrome.Rail, Margin = new Thickness(8, 8, 0, 0) };
        _drawButton = DrawTool();
        rail.Children.Add(_drawButton);
        DockPanel.SetDock(rail, Dock.Left);
        Children.Add(scroll);
        Children.Add(_readout);
        Children.Add(rail);
        Children.Add(_board);
        _days.SelectionChanged += (_, _) => { if (_ready) Reload(); };
        _subjects.SelectionChanged += (_, _) => { if (_ready) Reload(); };
        _board.GeometryChanged += () => Preview();
        _board.SelectionChanged += ShowReadout;
        _board.Sentence += text =>
        {
            _readout.Text = text;
            Note(text);
        };
        _board.BoxDrawn += OpenLibre;
        _ready = true;
        ToolsChanged?.Invoke();
        Reload();
    }

    public void Pull() { }

    public void FillTools(Panel host)
    {
        host.Children.Add(new TextBlock
        {
            Text = "El día, la materia y las cajas están sobre la hoja.",
            TextWrapping = TextWrapping.Wrap,
            Margin = new Thickness(8),
        });
    }

    public void FillCenter(Panel host) { }

    public bool ReleaseSelection()
    {
        if (!_board.Release()) return false;
        ShowReadout();
        return true;
    }

    static TextBlock Label(string text) => new()
    {
        Text = text,
        VerticalAlignment = VerticalAlignment.Center,
        Margin = new Thickness(8, 0, 4, 0),
    };

    static Button Tool(string text, Action click)
    {
        var button = Chrome.Word(text, click);
        button.MaxHeight = 40;
        return button;
    }

    Button DrawTool()
    {
        var mark = new Border
        {
            Width = 18,
            Height = 12,
            BorderBrush = Brushes.Black,
            BorderThickness = new Thickness(1.5),
            Background = Brushes.White,
        };
        var button = new Button
        {
            Content = mark,
            Width = 40,
            Height = 40,
            Margin = new Thickness(0, 4, 0, 0),
            Padding = new Thickness(0),
            HorizontalAlignment = HorizontalAlignment.Center,
            ToolTip = "Dibujar rectángulo",
            Background = Brushes.Transparent,
            BorderBrush = Brushes.Black,
            BorderThickness = new Thickness(0),
            Foreground = Brushes.Black,
            Template = Chrome.Bare,
        };
        button.Click += (_, _) => ToggleDraw();
        return button;
    }

    void ToggleGrid()
    {
        _grid = !_grid;
        _gridButton.FontWeight = _grid ? FontWeights.Bold : FontWeights.Normal;
        _board.GridOn = _grid;
        _board.InvalidateVisual();
    }

    void ToggleDraw()
    {
        _draw = !_draw;
        _board.DrawOn = _draw;
        _board.Cursor = _draw ? Cursors.Cross : Cursors.Arrow;
        _drawButton.FontWeight = _draw ? FontWeights.Bold : FontWeights.Normal;
        _drawButton.BorderThickness = new Thickness(0, 0, 0, _draw ? 3 : 0);
        if (_draw && !_grid) ToggleGrid();
    }

    void OpenLibre(LayoutBox box)
    {
        if (!AskLibre(box)) return;
        _board.AddLibre(box);
        ShowReadout();
        Preview();
    }

    bool AskLibre(LayoutBox box)
    {
        var heading = new TextBox { MinHeight = 32, Margin = new Thickness(0, 4, 0, 8) };
        var body = new TextBox { AcceptsReturn = true, TextWrapping = TextWrapping.Wrap, MinHeight = 96, VerticalScrollBarVisibility = ScrollBarVisibility.Auto };
        var imageName = new TextBlock { Margin = new Thickness(0, 4, 0, 0), TextWrapping = TextWrapping.Wrap };
        var pick = new Button { Content = "Elegir imagen", HorizontalAlignment = HorizontalAlignment.Left, Margin = new Thickness(0, 4, 0, 0) };
        pick.Click += (_, _) =>
        {
            var dialog = new OpenFileDialog { Filter = "Imagen|*.png;*.jpg;*.jpeg;*.webp" };
            if (dialog.ShowDialog() == true) imageName.Text = System.IO.Path.GetFileName(dialog.FileName);
        };
        var textChoice = new RadioButton { Content = "Texto", IsChecked = true, Margin = new Thickness(0, 8, 12, 0) };
        var imageChoice = new RadioButton { Content = "Imagen", Margin = new Thickness(0, 8, 12, 0) };
        var jsonChoice = new RadioButton { Content = "JSON", Margin = new Thickness(0, 8, 0, 0) };
        var choices = new StackPanel { Orientation = Orientation.Horizontal };
        choices.Children.Add(textChoice);
        choices.Children.Add(imageChoice);
        choices.Children.Add(jsonChoice);
        var white = new Border
        {
            Height = 72,
            Margin = new Thickness(0, 0, 0, 8),
            Background = Brushes.White,
            BorderBrush = new SolidColorBrush(Color.FromRgb(180, 180, 180)),
            BorderThickness = new Thickness(1),
        };
        var note = new TextBlock { Foreground = Brushes.DarkRed, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 8, 0, 0) };
        var ok = new Button { Content = "Listo", MinWidth = 88, Margin = new Thickness(0, 12, 8, 0), IsDefault = true };
        var cancel = new Button { Content = "Cancelar", MinWidth = 88, Margin = new Thickness(0, 12, 0, 0), IsCancel = true };
        var actions = new StackPanel { Orientation = Orientation.Horizontal };
        actions.Children.Add(ok);
        actions.Children.Add(cancel);
        var form = new StackPanel { Margin = new Thickness(16) };
        form.Children.Add(new TextBlock { Text = "Encabezado" });
        form.Children.Add(heading);
        form.Children.Add(white);
        form.Children.Add(choices);
        form.Children.Add(body);
        form.Children.Add(pick);
        form.Children.Add(imageName);
        form.Children.Add(note);
        form.Children.Add(actions);
        var window = new Window
        {
            Title = "Rectángulo",
            Width = 440,
            Height = 520,
            WindowStartupLocation = WindowStartupLocation.CenterOwner,
            Owner = Window.GetWindow(this),
            Content = form,
            ResizeMode = ResizeMode.NoResize,
        };
        var accepted = false;
        ok.Click += (_, _) =>
        {
            note.Text = "";
            var title = heading.Text.Trim();
            if (title.Length == 0)
            {
                note.Text = "Escribe el encabezado.";
                return;
            }
            string fill;
            string payload;
            if (imageChoice.IsChecked == true)
            {
                fill = "imagen";
                payload = imageName.Text.Trim();
                if (payload.Length == 0)
                {
                    note.Text = "Elige una imagen.";
                    return;
                }
            }
            else if (jsonChoice.IsChecked == true)
            {
                fill = "json";
                payload = body.Text.Trim();
                try
                {
                    if (payload.Length == 0 || JsonNode.Parse(payload) == null)
                    {
                        note.Text = "Ese JSON no se lee.";
                        return;
                    }
                }
                catch (System.Text.Json.JsonException)
                {
                    note.Text = "Ese JSON no se lee.";
                    return;
                }
            }
            else
            {
                fill = "texto";
                payload = body.Text.Trim();
            }
            box.Heading = title;
            box.Fill = fill;
            box.Body = payload;
            accepted = true;
            window.DialogResult = true;
        };
        return window.ShowDialog() == true && accepted;
    }

    int Day() => _days.SelectedItem is int day ? day : 51;

    string Section() => (_subjects.SelectedItem as ComboBoxItem)?.Tag as string ?? "len";

    string Path() => "/api/eoschool/curriculum/sheet-layout?day=" + Day() + "&section=" + Section();

    void Reload() => Dispatch(async ticket =>
    {
        var result = await _model.Api.GetAsync(Path());
        if (ticket != _load) return;
        if (result.Code != 200)
        {
            Note(Message(result));
            return;
        }
        _board.ApplyDocument(result.Body);
        ShowReadout();
    });

    void Preview() => Dispatch(async ticket =>
    {
        var result = await _model.Api.PostJsonAsync("/api/eoschool/curriculum/sheet-layout/preview?day=" + Day() + "&section=" + Section(), _board.LayoutJson());
        if (ticket != _load) return;
        if (result.Code != 200)
        {
            Note(Message(result));
            return;
        }
        _board.ApplySheet(result.Body);
    });

    void Save() => Dispatch(async ticket =>
    {
        var result = await _model.Api.PutJsonAsync(Path(), _board.LayoutJson());
        if (ticket != _load) return;
        if (result.Code != 200)
        {
            Note(Message(result));
            return;
        }
        _board.ApplyDocument(result.Body);
        ShowReadout();
        Note("Disposición guardada.");
    });

    void AddBox() => Add("pregunta", "escribe", "No queda una pregunta sin caja.");

    void AddImage() => Add("imagen", "", "No queda una imagen sin caja.");

    void Add(string first, string second, string empty)
    {
        if (!_board.AddNext(first, second))
        {
            Note(empty);
            return;
        }
        ShowReadout();
        Preview();
    }

    void ShowReadout() => _readout.Text = _board.Readout();

    async void Dispatch(Func<int, Task> work)
    {
        var ticket = ++_load;
        try
        {
            await work(ticket);
        }
        catch (Exception ex)
        {
            if (ticket == _load) Note("No se pudo completar.");
            ActionLog.Write("preparacion", ex.GetType().Name);
        }
    }

    void Note(string text)
    {
        _model.Notice = text;
        _model.Touch();
    }

    static string Message(HttpResult result)
    {
        var message = JsonRead.Str(JsonRead.Object(result.Body), "message");
        return message.Length == 0 ? "No se pudo completar." : message;
    }
}

sealed class LayoutBox
{
    public string Id = "";
    public string Type = "";
    public double X;
    public double Y;
    public double W;
    public double H;
    public double PromptH;
    public List<int> Cols = new();
    public string Heading = "";
    public string Fill = "";
    public string Body = "";

    public LayoutBox Copy() => new()
    {
        Id = Id,
        Type = Type,
        X = X,
        Y = Y,
        W = W,
        H = H,
        PromptH = PromptH,
        Cols = new List<int>(Cols),
        Heading = Heading,
        Fill = Fill,
        Body = Body,
    };
}

sealed class LayoutItem
{
    public string Id = "";
    public string Type = "";
    public string Label = "";
    public int Lines;
}

sealed class LayoutBoard : FrameworkElement
{
    public event Action? GeometryChanged;
    public event Action? SelectionChanged;
    public event Action<string>? Sentence;
    public event Action<LayoutBox>? BoxDrawn;

    public bool GridOn;
    public bool DrawOn;
    readonly List<LayoutBox> _rects = new();
    readonly List<LayoutItem> _items = new();
    List<LayoutBox> _before = new();
    (double L, double R)[] _cols = Array.Empty<(double, double)>();
    double[] _tops = Array.Empty<double>();
    double _contentTop = 14;
    double _row = 3;
    double _gap = 1;
    string _svg = "";
    string _selected = "";
    string _mode = "";
    LayoutBox? _draft;
    Point _down;
    ImageSource? _paper;
    string _paperSvg = "";
    int _paperPx;

    public LayoutBoard()
    {
        Focusable = true;
    }

    public bool Release()
    {
        if (_selected.Length == 0) return false;
        _selected = "";
        InvalidateVisual();
        SelectionChanged?.Invoke();
        return true;
    }

    public string Readout()
    {
        var box = Selected();
        if (box == null) return "Ninguna caja elegida.";
        var item = _items.FirstOrDefault(row => row.Id == box.Id);
        var name = item == null ? box.Id : item.Label;
        return name + "    x " + Num(box.X) + "    y " + Num(box.Y) + "    w " + Num(box.W) + "    h " + Num(box.H) + "    promptH " + Num(box.PromptH);
    }

    public void ApplyDocument(string json)
    {
        var root = JsonRead.Object(json);
        ReadLattice(root);
        _items.Clear();
        if (JsonRead.Array(root, "items") is { } items)
        {
            foreach (var node in items)
            {
                _items.Add(new LayoutItem
                {
                    Id = JsonRead.Str(node, "id"),
                    Type = JsonRead.Str(node, "type"),
                    Label = JsonRead.Str(node, "label"),
                    Lines = JsonRead.Int(node, "lines", 1),
                });
            }
        }
        _rects.Clear();
        if (root?["layout"] is JsonObject layout && layout["rects"] is JsonArray rects)
        {
            foreach (var node in rects) _rects.Add(ReadBox(node));
        }
        _selected = "";
        ApplySheet(json);
        SelectionChanged?.Invoke();
    }

    public void ApplySheet(string json)
    {
        var svg = JsonRead.Str(JsonRead.Object(json), "svg");
        if (svg.Contains("<svg", StringComparison.Ordinal)) _svg = svg;
        _paper = null;
        InvalidateVisual();
    }

    public string LayoutJson()
    {
        var b = new StringBuilder();
        b.Append("{\"grid\":\"day49\",\"w\":279.4,\"h\":215.9,\"rects\":[");
        for (var i = 0; i < _rects.Count; i++)
        {
            if (i > 0) b.Append(',');
            var box = _rects[i];
            b.Append("{\"id\":\"").Append(box.Id).Append("\",\"type\":\"").Append(box.Type).Append("\",");
            b.Append("\"x\":").Append(Plain(box.X)).Append(",\"y\":").Append(Plain(box.Y)).Append(',');
            b.Append("\"w\":").Append(Plain(box.W)).Append(",\"h\":").Append(Plain(box.H)).Append(',');
            b.Append("\"promptH\":").Append(Plain(box.PromptH)).Append(",\"cols\":[");
            for (var c = 0; c < box.Cols.Count; c++)
            {
                if (c > 0) b.Append(',');
                b.Append(box.Cols[c].ToString(CultureInfo.InvariantCulture));
            }
            b.Append(']');
            if (box.Type == "libre")
            {
                b.Append(",\"heading\":\"").Append(JsonText(box.Heading)).Append('"');
                b.Append(",\"fill\":\"").Append(JsonText(box.Fill)).Append('"');
                b.Append(",\"body\":\"").Append(JsonText(box.Body)).Append('"');
            }
            b.Append('}');
        }
        b.Append("]}");
        return b.ToString();
    }

    public bool AddNext(string first, string second)
    {
        var item = _items.FirstOrDefault(row => (row.Type == first || row.Type == second) && _rects.All(box => box.Id != row.Id));
        if (item == null || _cols.Length == 0 || _tops.Length == 0) return false;
        var promptBands = item.Type == "imagen" ? 0 : Math.Max(1, item.Lines);
        var bands = item.Type == "imagen" ? Math.Max(1, item.Lines) : promptBands + 2;
        var slot = FreeSlot(bands, 1);
        if (slot == null) return false;
        slot.Id = item.Id;
        slot.Type = item.Type;
        slot.PromptH = item.Type == "imagen" ? 0 : Block(promptBands);
        _rects.Add(slot);
        _selected = slot.Id;
        InvalidateVisual();
        return true;
    }

    public void AddLibre(LayoutBox box)
    {
        box.Type = "libre";
        box.PromptH = 0;
        box.Id = NextLibre();
        box.Cols = OverCols(box.X, box.W);
        _rects.Add(box);
        _selected = box.Id;
        InvalidateVisual();
        SelectionChanged?.Invoke();
    }

    protected override void OnMouseLeftButtonDown(MouseButtonEventArgs e)
    {
        Focus();
        CaptureMouse();
        _before = _rects.Select(box => box.Copy()).ToList();
        _down = ToMm(e.GetPosition(this));
        _draft = null;
        if (DrawOn && InContent(_down) && SpanCells(_down, _down, out var start))
        {
            _mode = "draft";
            _draft = start;
        }
        else _mode = Hit(_down, e.GetPosition(this));
        e.Handled = true;
        InvalidateVisual();
        SelectionChanged?.Invoke();
    }

    protected override void OnMouseMove(MouseEventArgs e)
    {
        if (!IsMouseCaptured || _mode.Length == 0) return;
        var now = ToMm(e.GetPosition(this));
        if (_mode == "draft")
        {
            if (SpanCells(_down, now, out var next)) _draft = next;
            InvalidateVisual();
            return;
        }
        MoveSelected(now.X - _down.X, now.Y - _down.Y);
        InvalidateVisual();
        SelectionChanged?.Invoke();
    }

    protected override void OnMouseLeftButtonUp(MouseButtonEventArgs e)
    {
        if (!IsMouseCaptured) return;
        ReleaseMouseCapture();
        if (_mode == "draft")
        {
            var box = _draft;
            _draft = null;
            _mode = "";
            InvalidateVisual();
            if (box == null || box.W < _row - 0.01 || box.H < _row - 0.01) return;
            if (_rects.Any(other => Overlap(box, other)))
            {
                Sentence?.Invoke("Ese rectángulo tapa otra respuesta.");
                return;
            }
            BoxDrawn?.Invoke(box);
            return;
        }
        var changed = !Same(_before, _rects);
        if (_mode.Length > 0 && Overlaps())
        {
            _rects.Clear();
            _rects.AddRange(_before);
            _mode = "";
            InvalidateVisual();
            SelectionChanged?.Invoke();
            Sentence?.Invoke("Ese rectángulo tapa otra respuesta.");
            return;
        }
        _mode = "";
        if (changed) GeometryChanged?.Invoke();
    }

    static string Num(double value) => value.ToString("0.00", CultureInfo.InvariantCulture).Replace('.', ',');

    static string Plain(double value) => Math.Round(value, 2).ToString("0.##", CultureInfo.InvariantCulture);

    static string JsonText(string value)
    {
        var b = new StringBuilder();
        foreach (var c in value)
        {
            switch (c)
            {
                case '\\': b.Append("\\\\"); break;
                case '"': b.Append("\\\""); break;
                case '\n': b.Append("\\n"); break;
                case '\r': b.Append("\\r"); break;
                case '\t': b.Append("\\t"); break;
                default:
                    if (c >= 32) b.Append(c);
                    break;
            }
        }
        return b.ToString();
    }

    string NextLibre()
    {
        var n = 1;
        foreach (var box in _rects)
        {
            if (!box.Id.StartsWith("libre-", StringComparison.Ordinal)) continue;
            if (int.TryParse(box.Id["libre-".Length..], NumberStyles.Integer, CultureInfo.InvariantCulture, out var found) && found >= n)
                n = found + 1;
        }
        return "libre-" + n.ToString(CultureInfo.InvariantCulture);
    }

    List<int> OverCols(double x, double w)
    {
        var right = x + w;
        var list = new List<int>();
        for (var i = 0; i < _cols.Length; i++)
        {
            if (x < _cols[i].R - 0.02 && _cols[i].L < right - 0.02) list.Add(i + 1);
        }
        return list;
    }

    List<double> ContentTops()
    {
        var list = new List<double>();
        foreach (var top in _tops)
        {
            if (top + 0.01 >= _contentTop) list.Add(top);
        }
        return list;
    }

    List<double> ModuleXs()
    {
        var list = new List<double>();
        if (_cols.Length == 0 || _row <= 0) return list;
        var step = _row + _gap;
        if (step <= 0) return list;
        var right = _cols[^1].R;
        for (var x = _cols[0].L; x + _row <= right + 0.02; x += step) list.Add(x);
        return list;
    }

    static int NearestMark(IReadOnlyList<double> marks, double value)
    {
        var best = 0;
        var dist = double.MaxValue;
        for (var i = 0; i < marks.Count; i++)
        {
            var gap = Math.Abs(marks[i] - value);
            if (gap < dist)
            {
                dist = gap;
                best = i;
            }
        }
        return best;
    }

    bool InContent(Point p)
    {
        var xs = ModuleXs();
        var ys = ContentTops();
        if (xs.Count == 0 || ys.Count == 0) return false;
        return p.X >= xs[0] - 0.8 && p.X <= xs[^1] + _row + 0.8 && p.Y >= ys[0] - 0.8 && p.Y <= ys[^1] + _row + 0.8;
    }

    bool SpanCells(Point a, Point b, out LayoutBox box)
    {
        box = new LayoutBox { Type = "libre" };
        var xs = ModuleXs();
        var ys = ContentTops();
        if (xs.Count == 0 || ys.Count == 0) return false;
        var ix0 = NearestMark(xs, a.X);
        var ix1 = NearestMark(xs, b.X);
        var iy0 = NearestMark(ys, a.Y);
        var iy1 = NearestMark(ys, b.Y);
        var x0 = Math.Min(ix0, ix1);
        var x1 = Math.Max(ix0, ix1);
        var y0 = Math.Min(iy0, iy1);
        var y1 = Math.Max(iy0, iy1);
        box.X = xs[x0];
        box.Y = ys[y0];
        box.W = Block(x1 - x0 + 1);
        box.H = Block(y1 - y0 + 1);
        return true;
    }

    static bool Same(List<LayoutBox> a, List<LayoutBox> b)
    {
        if (a.Count != b.Count) return false;
        for (var i = 0; i < a.Count; i++)
        {
            if (a[i].Id != b[i].Id || Math.Abs(a[i].X - b[i].X) > 0.001 || Math.Abs(a[i].Y - b[i].Y) > 0.001
                || Math.Abs(a[i].W - b[i].W) > 0.001 || Math.Abs(a[i].H - b[i].H) > 0.001
                || Math.Abs(a[i].PromptH - b[i].PromptH) > 0.001) return false;
        }
        return true;
    }

    void ReadLattice(JsonObject? root)
    {
        if (root?["lattice"] is not JsonObject lattice) return;
        _contentTop = JsonRead.Num(lattice, "contentTop");
        _row = JsonRead.Num(lattice, "row");
        if (_row <= 0) _row = 3;
        _gap = JsonRead.Num(lattice, "gap");
        if (lattice["columns"] is JsonArray columns)
        {
            var list = new List<(double, double)>();
            foreach (var node in columns)
            {
                if (node is not JsonArray pair || pair.Count < 2) continue;
                list.Add((pair[0]!.GetValue<double>(), pair[1]!.GetValue<double>()));
            }
            _cols = list.ToArray();
        }
        if (lattice["bandTops"] is JsonArray tops)
        {
            var list = new List<double>();
            foreach (var node in tops)
            {
                if (node != null) list.Add(node.GetValue<double>());
            }
            _tops = list.ToArray();
        }
    }

    static LayoutBox ReadBox(JsonNode? node) 
    {
        var box = new LayoutBox
        {
            Id = JsonRead.Str(node, "id"),
            Type = JsonRead.Str(node, "type"),
            X = JsonRead.Num(node, "x"),
            Y = JsonRead.Num(node, "y"),
            W = JsonRead.Num(node, "w"),
            H = JsonRead.Num(node, "h"),
            PromptH = JsonRead.Num(node, "promptH"),
            Heading = JsonRead.Str(node, "heading"),
            Fill = JsonRead.Str(node, "fill"),
            Body = JsonRead.Str(node, "body"),
        };
        if (node is JsonObject obj && obj["cols"] is JsonArray cols)
        {
            foreach (var col in cols)
            {
                if (col != null) box.Cols.Add(col.GetValue<int>());
            }
        }
        return box;
    }

    LayoutBox? Selected() => _rects.FirstOrDefault(box => box.Id == _selected);

    LayoutBox? FreeSlot(int bands, int span)
    {
        if (span < 1 || bands < 1) return null;
        for (var col = 0; col <= _cols.Length - span; col++)
        {
            var (x, w, cols) = Span(col, span);
            for (var band = 0; band <= _tops.Length - bands; band++)
            {
                if (_tops[band] + 0.01 < _contentTop) continue;
                var box = new LayoutBox { X = x, Y = _tops[band], W = w, H = Block(bands), Cols = cols };
                if (_rects.All(other => !Overlap(box, other))) return box;
            }
        }
        return null;
    }

    (double X, double W, List<int> Cols) Span(int start, int count)
    {
        var cols = new List<int>();
        for (var i = 0; i < count; i++) cols.Add(start + i + 1);
        return (_cols[start].L, _cols[start + count - 1].R - _cols[start].L, cols);
    }

    int BandCount(double height) => Math.Max(1, (int)Math.Round((height + _gap) / (_row + _gap)));

    double Block(int bands) => bands * _row + (bands - 1) * _gap;

    int NearestStart(double x, int span)
    {
        var best = 0;
        var dist = double.MaxValue;
        for (var i = 0; i <= _cols.Length - span; i++)
        {
            var gap = Math.Abs(_cols[i].L - x);
            if (gap < dist)
            {
                dist = gap;
                best = i;
            }
        }
        return best;
    }

    int IndexOfTop(double y)
    {
        var best = 0;
        var dist = double.MaxValue;
        for (var i = 0; i < _tops.Length; i++)
        {
            var gap = Math.Abs(_tops[i] - y);
            if (gap < dist)
            {
                dist = gap;
                best = i;
            }
        }
        return best;
    }

    int NearestBand(double y, int bands)
    {
        var first = 0;
        while (first < _tops.Length && _tops[first] + 0.01 < _contentTop) first++;
        var last = Math.Max(first, _tops.Length - bands);
        var best = first;
        var dist = double.MaxValue;
        for (var i = first; i <= last; i++)
        {
            var gap = Math.Abs(_tops[i] - y);
            if (gap < dist)
            {
                dist = gap;
                best = i;
            }
        }
        return best;
    }

    void MoveSelected(double dx, double dy)
    {
        var origin = _before.FirstOrDefault(box => box.Id == _selected);
        var box = Selected();
        if (origin == null || box == null || _cols.Length == 0) return;
        if (_mode == "prompt")
        {
            var total = BandCount(origin.H);
            var k = BandCount(Math.Max(_row, origin.PromptH + dy));
            if (k < 1) k = 1;
            if (k >= total) k = total - 1;
            box.PromptH = Block(k);
            return;
        }
        if (_mode == "right")
        {
            var start = Math.Max(0, origin.Cols.Min() - 1);
            var right = origin.X + origin.W + dx;
            var end = start;
            var dist = double.MaxValue;
            for (var i = start; i < _cols.Length; i++)
            {
                var gap = Math.Abs(_cols[i].R - right);
                if (gap < dist)
                {
                    dist = gap;
                    end = i;
                }
            }
            var span = Span(start, end - start + 1);
            box.X = span.X;
            box.W = span.W;
            box.Cols = span.Cols;
            return;
        }
        if (_mode == "bottom")
        {
            var start = IndexOfTop(origin.Y);
            var totalMin = box.Type == "imagen" ? 1 : BandCount(origin.PromptH) + 1;
            var bottom = origin.Y + origin.H + dy;
            var end = start;
            var dist = double.MaxValue;
            for (var i = start + totalMin - 1; i < _tops.Length; i++)
            {
                var edge = _tops[i] + _row;
                var gap = Math.Abs(edge - bottom);
                if (gap < dist)
                {
                    dist = gap;
                    end = i;
                }
            }
            var count = Math.Max(totalMin, end - start + 1);
            box.H = Block(count);
            return;
        }
        var spanCount = Math.Max(1, origin.Cols.Count);
        var col = NearestStart(origin.X + dx, spanCount);
        var placed = Span(col, spanCount);
        var bands = BandCount(origin.H);
        var top = NearestBand(origin.Y + dy, bands);
        box.X = placed.X;
        box.Y = _tops[top];
        box.W = placed.W;
        box.H = Block(bands);
        box.Cols = placed.Cols;
    }

    string Hit(Point mm, Point px)
    {
        var selected = Selected();
        if (selected != null)
        {
            var frame = SheetFrame();
            var rect = ToRect(selected, frame);
            if (selected.Type != "imagen")
            {
                var cut = frame.Y + (selected.Y + selected.PromptH) / InkSvg.PageH * frame.Height;
                if (Math.Abs(px.Y - cut) <= 8 && px.X >= rect.X && px.X <= rect.Right) return "prompt";
            }
            if (Math.Abs(px.X - rect.Right) <= 8 && px.Y >= rect.Y && px.Y <= rect.Bottom) return "right";
            if (Math.Abs(px.Y - rect.Bottom) <= 8 && px.X >= rect.X && px.X <= rect.Right) return "bottom";
        }
        for (var i = _rects.Count - 1; i >= 0; i--)
        {
            var box = _rects[i];
            if (mm.X >= box.X && mm.X <= box.X + box.W && mm.Y >= box.Y && mm.Y <= box.Y + box.H)
            {
                _selected = box.Id;
                return "move";
            }
        }
        _selected = "";
        return "";
    }

    static bool Overlap(LayoutBox a, LayoutBox b) =>
        a.X < b.X + b.W - 0.02 && b.X < a.X + a.W - 0.02 && a.Y < b.Y + b.H - 0.02 && b.Y < a.Y + a.H - 0.02;

    bool Overlaps()
    {
        for (var i = 0; i < _rects.Count; i++)
        {
            for (var j = i + 1; j < _rects.Count; j++)
            {
                if (Overlap(_rects[i], _rects[j])) return true;
            }
        }
        return false;
    }

    Rect SheetFrame()
    {
        const double pad = 12;
        var availW = Math.Max(1, ActualWidth - pad * 2);
        var availH = Math.Max(1, ActualHeight - pad * 2);
        var aspect = InkSvg.PageW / InkSvg.PageH;
        var width = availW;
        var height = width / aspect;
        if (height > availH)
        {
            height = availH;
            width = height * aspect;
        }
        return new Rect(pad + (availW - width) / 2, pad + (availH - height) / 2, width, height);
    }

    Point ToMm(Point at)
    {
        var frame = SheetFrame();
        return new Point(
            (at.X - frame.X) / Math.Max(1, frame.Width) * InkSvg.PageW,
            (at.Y - frame.Y) / Math.Max(1, frame.Height) * InkSvg.PageH);
    }

    Rect ToRect(LayoutBox box, Rect frame) => new(
        frame.X + box.X / InkSvg.PageW * frame.Width,
        frame.Y + box.Y / InkSvg.PageH * frame.Height,
        box.W / InkSvg.PageW * frame.Width,
        box.H / InkSvg.PageH * frame.Height);

    protected override void OnRender(DrawingContext dc)
    {
        var frame = SheetFrame();
        dc.DrawRectangle(Brushes.White, new Pen(Brushes.Gray, 1), frame);
        var px = Math.Max(1, (int)frame.Width);
        if (_paper == null || _paperSvg != _svg || _paperPx != px)
        {
            _paperSvg = _svg;
            _paperPx = px;
            _paper = _svg.Contains("<svg", StringComparison.Ordinal) ? SheetRaster.Paper(_svg, px) : null;
        }
        if (_paper != null) dc.DrawImage(_paper, frame);
        if (GridOn) DrawGrid(dc, frame);
        foreach (var box in _rects) PaintBox(dc, frame, box, box.Id == _selected);
        if (_draft != null) PaintBox(dc, frame, _draft, true);
    }

    void PaintBox(DrawingContext dc, Rect frame, LayoutBox box, bool chosen)
    {
        var rect = ToRect(box, frame);
        var pen = new Pen(chosen ? Brushes.Black : new SolidColorBrush(Color.FromArgb(90, 0, 0, 0)), chosen ? 1.5 : 1);
        if (box.Type == "libre")
        {
            dc.DrawRectangle(Brushes.White, pen, rect);
            var dpi = VisualTreeHelper.GetDpi(this).PixelsPerDip;
            var width = Math.Max(8, rect.Width - 8);
            if (box.Heading.Length > 0)
            {
                var title = new FormattedText(box.Heading, CultureInfo.CurrentCulture, FlowDirection.LeftToRight, new Typeface("Segoe UI"), 12, Brushes.Black, dpi)
                {
                    MaxTextWidth = width,
                    MaxLineCount = 1,
                    Trimming = TextTrimming.CharacterEllipsis,
                };
                dc.DrawText(title, new Point(rect.X + 4, rect.Y + 2));
            }
            if (box.Body.Length == 0) return;
            var line = new FormattedText(box.Body, CultureInfo.CurrentCulture, FlowDirection.LeftToRight, new Typeface("Segoe UI"), 11, Brushes.DimGray, dpi)
            {
                MaxTextWidth = width,
                MaxLineCount = 3,
                Trimming = TextTrimming.CharacterEllipsis,
            };
            dc.DrawText(line, new Point(rect.X + 4, rect.Y + 18));
            return;
        }
        dc.DrawRectangle(null, pen, rect);
        if (!chosen || box.Type == "imagen") return;
        var cut = frame.Y + (box.Y + box.PromptH) / InkSvg.PageH * frame.Height;
        dc.DrawLine(new Pen(Brushes.Black, 1), new Point(rect.X, cut), new Point(rect.Right, cut));
    }

    void DrawGrid(DrawingContext dc, Rect frame)
    {
        var band = new Pen(new SolidColorBrush(Color.FromArgb(48, 176, 112, 64)), 1);
        band.Freeze();
        double X(double mm) => frame.X + mm / InkSvg.PageW * frame.Width;
        double Y(double mm) => frame.Y + mm / InkSvg.PageH * frame.Height;
        var xs = ModuleXs();
        var ys = ContentTops();
        if (xs.Count == 0 || ys.Count == 0) return;
        var left = xs[0];
        var right = xs[^1] + _row;
        var y0 = ys[0];
        var y1 = ys[^1] + _row;
        foreach (var top in ys)
        {
            dc.DrawLine(band, new Point(X(left), Y(top)), new Point(X(right), Y(top)));
            dc.DrawLine(band, new Point(X(left), Y(top + _row)), new Point(X(right), Y(top + _row)));
        }
        foreach (var x in xs)
        {
            dc.DrawLine(band, new Point(X(x), Y(y0)), new Point(X(x), Y(y1)));
            dc.DrawLine(band, new Point(X(x + _row), Y(y0)), new Point(X(x + _row), Y(y1)));
        }
    }
}
