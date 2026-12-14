using System.Globalization;
using System.IO;
using System.Text;
using System.Text.Json.Nodes;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Threading;
using Microsoft.Win32;

namespace Homeschool;

public sealed class PreparacionView : DockPanel, ILiveView, IPageTools
{
    readonly AppModel _model;
    readonly ComboBox _level = Picker(96);
    readonly ComboBox _weeks = Picker(52);
    readonly ComboBox _days = Picker(52);
    readonly ComboBox _subjects = Picker(148);
    readonly ComboBox _kind = Picker(108);
    readonly TextBlock _readout = new() { Margin = new Thickness(8, 2, 8, 2), FontSize = 14 };
    readonly LayoutBoard _board = new();
    readonly StackPanel _sheetRail = new() { Width = 56, Margin = new Thickness(0, 4, 4, 0) };
    readonly ScrollViewer _side = new() { Width = 220, Visibility = Visibility.Collapsed, VerticalScrollBarVisibility = ScrollBarVisibility.Auto };
    readonly StackPanel _sideBody = new();
    readonly Button _gridButton;
    readonly Button _drawButton;
    readonly Button _addQuestion;
    readonly Button _addImage;
    readonly DispatcherTimer _save;
    bool _ready;
    bool _filling;
    bool _grid;
    bool _draw;
    int _load;

    static readonly (int Week, int Day)[] Calendar =
    {
        (10, 46), (10, 47), (10, 48), (10, 49), (10, 50),
        (11, 51), (11, 52), (11, 53), (11, 54), (11, 55),
    };

    public event Action? ToolsChanged;

    public PreparacionView(AppModel model)
    {
        _model = model;
        _board.ReadBytes = _model.Store.ReadBytes;
        var row = new StackPanel { Orientation = Orientation.Horizontal };
        _level.Items.Add("3er grado");
        _level.SelectedIndex = 0;
        _level.ToolTip = "Nivel";
        row.Children.Add(_level);
        foreach (var week in Calendar.Select(item => item.Week).Distinct()) _weeks.Items.Add(week);
        _weeks.SelectedItem = 11;
        _weeks.ToolTip = "Semana";
        row.Children.Add(_weeks);
        _days.ToolTip = "Día";
        row.Children.Add(_days);
        foreach (var (id, label) in Subjects.All)
            _subjects.Items.Add(new ComboBoxItem { Content = label, Tag = id });
        foreach (ComboBoxItem item in _subjects.Items)
        {
            if (item.Tag as string == "len") _subjects.SelectedItem = item;
        }
        _subjects.ToolTip = "Clase";
        row.Children.Add(_subjects);
        foreach (var (id, label) in new[] { ("clase", "clase"), ("preguntas", "preguntas"), ("evidencias", "evidencias") })
            _kind.Items.Add(new ComboBoxItem { Content = label, Tag = id });
        _kind.SelectedIndex = 1;
        _kind.ToolTip = "Tipo";
        row.Children.Add(_kind);
        _gridButton = Tool("Ver cuadrícula", ToggleGrid);
        row.Children.Add(_gridButton);
        _addQuestion = Tool("Agregar rectángulo", AddBox);
        _addImage = Tool("Agregar imagen", AddImage);
        row.Children.Add(_addQuestion);
        row.Children.Add(_addImage);
        row.Children.Add(Tool("Guardar", Save));
        var scroll = new ScrollViewer
        {
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
            VerticalAlignment = VerticalAlignment.Top,
            Height = 34,
            Margin = new Thickness(4, 4, 4, 0),
            Content = row,
        };
        DockPanel.SetDock(scroll, Dock.Top);
        DockPanel.SetDock(_readout, Dock.Top);
        var rail = new StackPanel { Width = 48, Margin = new Thickness(4, 4, 0, 0) };
        _drawButton = DrawTool();
        rail.Children.Add(_drawButton);
        DockPanel.SetDock(rail, Dock.Left);
        DockPanel.SetDock(_sheetRail, Dock.Right);
        _side.Content = _sideBody;
        DockPanel.SetDock(_side, Dock.Right);
        Children.Add(scroll);
        Children.Add(_readout);
        Children.Add(rail);
        Children.Add(_sheetRail);
        Children.Add(_side);
        Children.Add(_board);
        FillDays();
        _weeks.SelectionChanged += (_, _) => { if (_ready) FillDays(); };
        _days.SelectionChanged += (_, _) => { if (_ready) Reload(); };
        _subjects.SelectionChanged += (_, _) => { if (_ready) Reload(); };
        _kind.SelectionChanged += (_, _) =>
        {
            if (!_ready || _filling) return;
            if ((_kind.SelectedItem as ComboBoxItem)?.Tag is string kind) _board.SetKind(kind);
        };
        _board.GeometryChanged += () =>
        {
            Preview();
            QueueSave();
        };
        _board.SelectionChanged += () =>
        {
            ShowReadout();
            ShowSide();
        };
        _board.SheetsChanged += SyncSheets;
        _board.Sentence += text =>
        {
            _readout.Text = text;
            Note(text);
        };
        _board.BoxDrawn += box =>
        {
            _board.AddLibre(box);
            ShowSide();
            QueueSave();
        };
        _board.Removed += () =>
        {
            Preview();
            QueueSave();
        };
        _board.PhotoRequested += LoadPhoto;
        _board.AnswerPlaced += () =>
        {
            ShowSide();
            QueueSave();
        };
        _save = new DispatcherTimer { Interval = TimeSpan.FromMilliseconds(450) };
        _save.Tick += (_, _) =>
        {
            _save.Stop();
            Persist();
        };
        _ready = true;
        SyncSheets();
        ToolsChanged?.Invoke();
        Reload();
    }

    public void Pull() { }

    public bool HasDynamicMenu => false;

    public void FillTools(Panel host) { }

    public void FillCenter(Panel host) { }

    public bool ReleaseSelection()
    {
        if (!_board.Release()) return false;
        ShowReadout();
        return true;
    }

    static ComboBox Picker(double minWidth) => new()
    {
        MinWidth = minWidth,
        MinHeight = 30,
        MaxHeight = 30,
        Margin = new Thickness(0, 0, 4, 0),
        VerticalAlignment = VerticalAlignment.Center,
    };

    static Button Tool(string text, Action click)
    {
        var button = Chrome.Word(text, click);
        button.MinHeight = 30;
        button.MaxHeight = 30;
        button.Margin = new Thickness(0, 0, 4, 0);
        return button;
    }

    Button DrawTool()
    {
        var mark = new Border
        {
            Width = 14,
            Height = 9,
            BorderBrush = Brushes.Black,
            BorderThickness = new Thickness(1.5),
            Background = Brushes.White,
        };
        var button = new Button
        {
            Content = mark,
            Width = 30,
            Height = 30,
            Margin = new Thickness(0),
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

    void FillDays()
    {
        var week = _weeks.SelectedItem is int chosen ? chosen : 11;
        var hold = _ready;
        _ready = false;
        var previous = _days.SelectedItem is int day ? day : 51;
        _days.Items.Clear();
        foreach (var row in Calendar)
        {
            if (row.Week == week) _days.Items.Add(row.Day);
        }
        if (!_days.Items.Contains(previous) && _days.Items.Count > 0) previous = (int)_days.Items[0]!;
        _days.SelectedItem = previous;
        _ready = hold;
        if (hold) Reload();
    }

    void SyncSheets()
    {
        _sheetRail.Children.Clear();
        var add = new Button
        {
            Content = "+",
            Width = 30,
            Height = 30,
            Margin = new Thickness(0, 0, 0, 4),
            ToolTip = "Nueva hoja",
            HorizontalAlignment = HorizontalAlignment.Center,
        };
        add.Click += (_, _) => _board.AddSheet();
        _sheetRail.Children.Add(add);
        foreach (var (id, on) in _board.SheetButtons())
        {
            var sheet = id;
            var button = new Button
            {
                Content = id,
                Width = 30,
                Height = 30,
                Margin = new Thickness(0, 0, 0, 4),
                FontWeight = on ? FontWeights.Bold : FontWeights.Normal,
                HorizontalAlignment = HorizontalAlignment.Center,
                ToolTip = "Hoja " + id,
            };
            button.Click += (_, _) => _board.SelectSheet(sheet);
            _sheetRail.Children.Add(button);
        }
        _filling = true;
        foreach (ComboBoxItem item in _kind.Items)
        {
            if (item.Tag as string == _board.CurrentKind) _kind.SelectedItem = item;
        }
        _filling = false;
        var questions = _board.CurrentKind == "preguntas";
        _addQuestion.IsEnabled = questions;
        _addImage.IsEnabled = questions;
        if (_board.CurrentKind == "evidencias" && _draw)
        {
            _draw = false;
            _board.DrawOn = false;
            _drawButton.BorderThickness = new Thickness(0);
        }
        ShowSide();
    }

    void ShowSide()
    {
        var box = _board.Chosen();
        if (box == null || box.Type != "libre" || _board.CurrentKind == "evidencias")
        {
            _side.Visibility = Visibility.Collapsed;
            return;
        }
        _filling = true;
        _side.Visibility = Visibility.Visible;
        _sideBody.Children.Clear();
        _sideBody.Margin = new Thickness(8, 4, 8, 8);
        _sideBody.Children.Add(Field("Encabezado", box.Heading, text =>
        {
            box.Heading = text;
            _board.InvalidateVisual();
            QueueSave();
        }));
        for (var i = 0; i < box.Parts.Count; i++)
        {
            var index = i;
            var part = box.Parts[i];
            var row = new DockPanel { Margin = new Thickness(0, 6, 0, 0), LastChildFill = true };
            var remove = new Button { Content = "×", Width = 30, Height = 30, ToolTip = "Quitar campo" };
            DockPanel.SetDock(remove, Dock.Right);
            remove.Click += (_, _) =>
            {
                if (index < box.Parts.Count) box.Parts.RemoveAt(index);
                _board.InvalidateVisual();
                ShowSide();
                QueueSave();
            };
            row.Children.Add(remove);
            if (part.Kind == "imagen")
            {
                var stack = new StackPanel();
                stack.Children.Add(new TextBlock { Text = part.Body.Length == 0 ? "Imagen" : part.Body, TextWrapping = TextWrapping.Wrap });
                var tools = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 4, 0, 0) };
                var image = part;
                tools.Children.Add(MoveIcon("\uE76B", "Izquierda", () => NudgeImage(image, -0.08, 0, 1)));
                tools.Children.Add(MoveIcon("\uE70E", "Arriba", () => NudgeImage(image, 0, -0.08, 1)));
                tools.Children.Add(MoveIcon("\uE76C", "Derecha", () => NudgeImage(image, 0.08, 0, 1)));
                tools.Children.Add(MoveIcon("\uE70D", "Abajo", () => NudgeImage(image, 0, 0.08, 1)));
                tools.Children.Add(MoveIcon("\uE8A3", "Agrandar", () => NudgeImage(image, 0, 0, 1.2)));
                tools.Children.Add(MoveIcon("\uE71F", "Reducir", () => NudgeImage(image, 0, 0, 1 / 1.2)));
                stack.Children.Add(tools);
                row.Children.Add(stack);
            }
            else if (part.Kind == "respuesta")
            {
                row.Children.Add(new TextBlock { Text = "Espacio de respuesta", VerticalAlignment = VerticalAlignment.Center });
            }
            else
            {
                var text = new TextBox { Text = part.Body, AcceptsReturn = true, TextWrapping = TextWrapping.Wrap, MinHeight = 48 };
                text.TextChanged += (_, _) =>
                {
                    if (_filling) return;
                    part.Body = text.Text;
                    _board.InvalidateVisual();
                    QueueSave();
                };
                row.Children.Add(text);
            }
            _sideBody.Children.Add(row);
        }
        var actions = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 8, 0, 0) };
        var textButton = new Button { Content = "Texto", MinHeight = 30, Margin = new Thickness(0, 0, 4, 0) };
        textButton.Click += (_, _) =>
        {
            box.Parts.Add(new LibrePart { Kind = "texto" });
            _board.InvalidateVisual();
            ShowSide();
            QueueSave();
        };
        actions.Children.Add(textButton);
        if (_board.CurrentKind == "preguntas")
        {
            var answerButton = new Button { Content = "Respuesta", MinHeight = 30, Margin = new Thickness(0, 0, 4, 0), ToolTip = "Espacio de respuesta" };
            answerButton.Click += (_, _) =>
            {
                _draw = false;
                _board.DrawOn = false;
                _drawButton.BorderThickness = new Thickness(0);
                _board.BeginAnswer();
                Note("Marca el espacio de respuesta dentro del rectángulo.");
            };
            actions.Children.Add(answerButton);
        }
        var imageButton = new Button { Content = "Imagen", MinHeight = 30 };
        imageButton.Click += (_, _) => AddPartImage(box);
        actions.Children.Add(imageButton);
        _sideBody.Children.Add(actions);
        _filling = false;
    }

    static Button MoveIcon(string glyph, string tip, Action click)
    {
        var button = new Button
        {
            Content = glyph,
            FontFamily = new FontFamily("Segoe MDL2 Assets"),
            Width = 30,
            Height = 30,
            Margin = new Thickness(0, 0, 2, 0),
            Padding = new Thickness(0),
            ToolTip = tip,
        };
        button.Click += (_, _) => click();
        return button;
    }

    void NudgeImage(LibrePart part, double dx, double dy, double factor)
    {
        part.PanX = Math.Clamp(part.PanX + dx, -2, 2);
        part.PanY = Math.Clamp(part.PanY + dy, -2, 2);
        var scale = part.Scale > 0 ? part.Scale : 1;
        if (Math.Abs(factor - 1) > 0.001) part.Scale = Math.Clamp(scale * factor, 0.25, 8);
        _board.InvalidateVisual();
        QueueSave();
    }

    FrameworkElement Field(string tip, string value, Action<string> changed)
    {
        var box = new TextBox { Text = value, MinHeight = 30, ToolTip = tip };
        box.TextChanged += (_, _) =>
        {
            if (!_filling) changed(box.Text);
        };
        return box;
    }

    void AddPartImage(LayoutBox box)
    {
        var dialog = new OpenFileDialog { Filter = "Imagen|*.png;*.jpg;*.jpeg;*.webp" };
        if (dialog.ShowDialog() != true) return;
        byte[] bytes;
        try
        {
            bytes = File.ReadAllBytes(dialog.FileName);
        }
        catch
        {
            Note("No se pudo leer la imagen.");
            return;
        }
        var local = "media/prep/" + Day() + "_" + Section() + "_" + box.Id + "_" + Guid.NewGuid().ToString("N")[..8] + Path.GetExtension(dialog.FileName);
        _model.Store.WriteBytes(local, bytes);
        box.Parts.Add(new LibrePart
        {
            Kind = "imagen",
            Body = Path.GetFileName(dialog.FileName),
            Local = local,
            Picture = Decode(bytes),
        });
        _board.InvalidateVisual();
        ShowSide();
        QueueSave();
    }

    void LoadPhoto(int slot)
    {
        var dialog = new OpenFileDialog { Filter = "Imagen|*.png;*.jpg;*.jpeg;*.webp" };
        if (dialog.ShowDialog() != true) return;
        byte[] bytes;
        try
        {
            bytes = File.ReadAllBytes(dialog.FileName);
        }
        catch
        {
            Note("No se pudo leer la imagen.");
            return;
        }
        var local = "media/prep/" + Day() + "_" + Section() + "_" + _board.CurrentId + "_" + slot.ToString(CultureInfo.InvariantCulture) + Path.GetExtension(dialog.FileName);
        _model.Store.WriteBytes(local, bytes);
        _board.SetPhoto(slot, local, Decode(bytes));
        QueueSave();
    }

    static ImageSource? Decode(byte[] bytes)
    {
        try
        {
            var image = new BitmapImage();
            using var stream = new MemoryStream(bytes);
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

    void QueueSave()
    {
        _save.Stop();
        _save.Start();
    }

    void Persist()
    {
        var json = _board.LayoutJson();
        var local = "docs/sheet-layout/" + Day() + "_" + Section() + ".json";
        _model.SaveLocalAndQueue(local, json, "PUT", LayoutPath(), local, json);
    }

    int Day() => _days.SelectedItem is int day ? day : 51;

    string Section() => (_subjects.SelectedItem as ComboBoxItem)?.Tag as string ?? "len";

    string LayoutPath() => "/api/eoschool/curriculum/sheet-layout?day=" + Day() + "&section=" + Section();

    void Reload() => Dispatch(async ticket =>
    {
        var result = await _model.Api.GetAsync(LayoutPath());
        if (ticket != _load) return;
        if (result.Code != 200)
        {
            Note(Message(result));
            return;
        }
        _board.ApplyDocument(result.Body);
        SyncSheets();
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

    void Save()
    {
        _save.Stop();
        Persist();
    }

    void AddBox()
    {
        if (_board.CurrentKind != "preguntas")
        {
            Note("Esta hoja no acepta preguntas.");
            return;
        }
        Add("pregunta", "escribe", "No queda una pregunta sin caja.");
    }

    void AddImage() => Add("imagen", "", "No queda una imagen sin caja.");

    void Add(string first, string second, string empty)
    {
        if (_board.CurrentKind != "preguntas")
        {
            Note("Esta hoja no acepta preguntas.");
            return;
        }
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
    public string Sheet = "";
    public double AnswerH;
    public List<LibrePart> Parts = new();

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
        Sheet = Sheet,
        AnswerH = AnswerH,
        Parts = Parts.Select(part => new LibrePart { Kind = part.Kind, Body = part.Body, Local = part.Local, Picture = part.Picture, X = part.X, Y = part.Y, W = part.W, H = part.H, PanX = part.PanX, PanY = part.PanY, Scale = part.Scale }).ToList(),
    };
}

sealed class LibrePart
{
    public string Kind = "texto";
    public string Body = "";
    public string Local = "";
    public ImageSource? Picture;
    public double X;
    public double Y;
    public double W;
    public double H;
    public double PanX;
    public double PanY;
    public double Scale;
}

sealed class PrepSheet
{
    public string Id = "1";
    public string Kind = "preguntas";
    public string[] Photos = ["", "", "", "", "", ""];
    public ImageSource?[] Pictures = new ImageSource?[6];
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
    public event Action? SheetsChanged;
    public event Action? Removed;
    public event Action<string>? Sentence;
    public event Action<LayoutBox>? BoxDrawn;
    public event Action<int>? PhotoRequested;
    public event Action? AnswerPlaced;

    public bool GridOn;
    public bool DrawOn;
    public bool PlaceAnswer;
    public Func<string, byte[]?>? ReadBytes;
    readonly List<PrepSheet> _sheets = [new()];
    int _sheet;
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

    public string CurrentKind => _sheets[_sheet].Kind;

    public string CurrentId => _sheets[_sheet].Id;

    public IReadOnlyList<(string Id, bool On)> SheetButtons()
    {
        var list = new List<(string, bool)>();
        for (var i = 0; i < _sheets.Count; i++) list.Add((_sheets[i].Id, i == _sheet));
        return list;
    }

    public LayoutBox? Chosen() => OnSheet(Selected()) ? Selected() : null;

    public void SelectSheet(string id)
    {
        var index = _sheets.FindIndex(sheet => sheet.Id == id);
        if (index < 0 || index == _sheet) return;
        _sheet = index;
        _selected = "";
        InvalidateVisual();
        SheetsChanged?.Invoke();
        SelectionChanged?.Invoke();
    }

    public void AddSheet()
    {
        var n = 1;
        foreach (var sheet in _sheets)
        {
            if (int.TryParse(sheet.Id, NumberStyles.Integer, CultureInfo.InvariantCulture, out var found) && found >= n) n = found + 1;
        }
        _sheets.Add(new PrepSheet { Id = n.ToString(CultureInfo.InvariantCulture), Kind = "preguntas" });
        _sheet = _sheets.Count - 1;
        _selected = "";
        InvalidateVisual();
        SheetsChanged?.Invoke();
        SelectionChanged?.Invoke();
        Removed?.Invoke();
    }

    public void SetKind(string kind)
    {
        if (kind is not ("clase" or "preguntas" or "evidencias")) return;
        _sheets[_sheet].Kind = kind;
        if (kind != "preguntas") _selected = "";
        InvalidateVisual();
        SheetsChanged?.Invoke();
        SelectionChanged?.Invoke();
        Removed?.Invoke();
    }

    public void SetPhoto(int slot, string local, ImageSource? picture)
    {
        if (slot < 0 || slot > 5) return;
        _sheets[_sheet].Photos[slot] = local;
        _sheets[_sheet].Pictures[slot] = picture;
        InvalidateVisual();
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
        _sheets.Clear();
        if (root?["layout"] is JsonObject layout)
        {
            if (layout["sheets"] is JsonArray sheets)
            {
                foreach (var node in sheets)
                {
                    var kind = JsonRead.Str(node, "kind");
                    if (kind is not ("clase" or "preguntas" or "evidencias")) kind = "preguntas";
                    var sheet = new PrepSheet { Id = JsonRead.Str(node, "id"), Kind = kind };
                    if (sheet.Id.Length == 0) sheet.Id = (_sheets.Count + 1).ToString(CultureInfo.InvariantCulture);
                    if (node is JsonObject obj && obj["photos"] is JsonArray photos)
                    {
                        for (var i = 0; i < photos.Count && i < 6; i++)
                        {
                            sheet.Photos[i] = photos[i]?.ToString() ?? "";
                            if (sheet.Photos[i].Length > 0) sheet.Pictures[i] = DecodeLocal(sheet.Photos[i]);
                        }
                    }
                    _sheets.Add(sheet);
                }
            }
            if (layout["rects"] is JsonArray rects)
            {
                foreach (var node in rects) _rects.Add(ReadBox(node));
            }
        }
        if (_sheets.Count == 0) _sheets.Add(new PrepSheet());
        _sheet = 0;
        foreach (var box in _rects)
        {
            if (box.Sheet.Length == 0) box.Sheet = _sheets[0].Id;
            foreach (var part in box.Parts)
            {
                if (part.Kind == "imagen" && part.Local.Length > 0) part.Picture = DecodeLocal(part.Local);
            }
        }
        _selected = "";
        ApplySheet(json);
        SheetsChanged?.Invoke();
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
        b.Append("{\"grid\":\"day49\",\"w\":279.4,\"h\":215.9,\"sheets\":[");
        for (var s = 0; s < _sheets.Count; s++)
        {
            if (s > 0) b.Append(',');
            var sheet = _sheets[s];
            b.Append("{\"id\":\"").Append(JsonText(sheet.Id)).Append("\",\"kind\":\"").Append(JsonText(sheet.Kind)).Append("\",\"photos\":[");
            for (var p = 0; p < sheet.Photos.Length; p++)
            {
                if (p > 0) b.Append(',');
                b.Append('"').Append(JsonText(sheet.Photos[p])).Append('"');
            }
            b.Append("]}");
        }
        b.Append("],\"rects\":[");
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
            if (box.Sheet.Length > 0) b.Append(",\"sheet\":\"").Append(JsonText(box.Sheet)).Append('"');
            if (box.Type == "libre")
            {
                b.Append(",\"heading\":\"").Append(JsonText(box.Heading)).Append('"');
                if (box.AnswerH > 0) b.Append(",\"answerH\":").Append(Plain(box.AnswerH));
                b.Append(",\"parts\":[");
                for (var p = 0; p < box.Parts.Count; p++)
                {
                    if (p > 0) b.Append(',');
                    var part = box.Parts[p];
                    b.Append("{\"kind\":\"").Append(JsonText(part.Kind)).Append("\",\"body\":\"").Append(JsonText(part.Body)).Append("\",\"local\":\"").Append(JsonText(part.Local)).Append('"');
                    if (part.Kind == "respuesta")
                    {
                        b.Append(",\"x\":").Append(Plain(part.X)).Append(",\"y\":").Append(Plain(part.Y));
                        b.Append(",\"w\":").Append(Plain(part.W)).Append(",\"h\":").Append(Plain(part.H));
                    }
                    if (part.Kind == "imagen")
                    {
                        if (Math.Abs(part.PanX) > 0.001) b.Append(",\"panX\":").Append(Plain(part.PanX));
                        if (Math.Abs(part.PanY) > 0.001) b.Append(",\"panY\":").Append(Plain(part.PanY));
                        if (part.Scale > 0 && Math.Abs(part.Scale - 1) > 0.001) b.Append(",\"scale\":").Append(Plain(part.Scale));
                    }
                    b.Append('}');
                }
                b.Append(']');
            }
            b.Append('}');
        }
        b.Append("]}");
        return b.ToString();
    }

    public bool AddNext(string first, string second)
    {
        var item = _items.FirstOrDefault(row => (row.Type == first || row.Type == second) && _rects.All(box => box.Id != row.Id));
        if (CurrentKind != "preguntas" || item == null || _cols.Length == 0 || _tops.Length == 0) return false;
        var promptBands = item.Type == "imagen" ? 0 : Math.Max(1, item.Lines);
        var bands = item.Type == "imagen" ? Math.Max(1, item.Lines) : promptBands + 2;
        var slot = FreeSlot(bands, 1);
        if (slot == null) return false;
        slot.Id = item.Id;
        slot.Type = item.Type;
        slot.Sheet = CurrentId;
        slot.PromptH = item.Type == "imagen" ? 0 : Block(promptBands);
        _rects.Add(slot);
        _selected = slot.Id;
        InvalidateVisual();
        return true;
    }

    public void BeginAnswer()
    {
        if (CurrentKind != "preguntas" || Chosen() is not { Type: "libre" }) return;
        PlaceAnswer = true;
        DrawOn = false;
        Cursor = Cursors.Cross;
        InvalidateVisual();
    }

    public void AddLibre(LayoutBox box)
    {
        box.Type = "libre";
        box.PromptH = 0;
        box.Sheet = CurrentId;
        if (CurrentKind == "preguntas" && BandCount(box.H) >= 3) box.AnswerH = Block(1);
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
        if (CurrentKind == "evidencias")
        {
            ReleaseMouseCapture();
            var slot = PhotoSlot(e.GetPosition(this));
            _mode = "";
            if (slot >= 0) PhotoRequested?.Invoke(slot);
            e.Handled = true;
            return;
        }
        if (TrashHit(e.GetPosition(this)))
        {
            ReleaseMouseCapture();
            _mode = "";
            _rects.RemoveAll(box => box.Id == _selected);
            _selected = "";
            InvalidateVisual();
            SelectionChanged?.Invoke();
            Removed?.Invoke();
            e.Handled = true;
            return;
        }
        if (PlaceAnswer && Chosen() is { Type: "libre" } host && InsideBox(_down, host) && SpanInside(host, _down, _down, out var ink))
        {
            _mode = "answer";
            _draft = ink;
        }
        else if (PlaceAnswer)
        {
            PlaceAnswer = false;
            Cursor = Cursors.Arrow;
            _mode = Hit(_down, e.GetPosition(this));
        }
        else if (DrawOn && CurrentKind != "evidencias" && InContent(_down) && SpanCells(_down, _down, out var start))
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
        if (_mode == "answer" && Chosen() is { Type: "libre" } host && SpanInside(host, _down, now, out var ink))
        {
            _draft = ink;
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
        if (_mode == "answer")
        {
            var ink = _draft;
            _draft = null;
            _mode = "";
            PlaceAnswer = false;
            Cursor = Cursors.Arrow;
            InvalidateVisual();
            if (ink != null && Chosen() is { Type: "libre" } host && ink.W >= _row - 0.01 && ink.H >= _row - 0.01)
            {
                host.Parts.RemoveAll(part => part.Kind == "respuesta");
                host.Parts.Add(new LibrePart { Kind = "respuesta", X = ink.X, Y = ink.Y, W = ink.W, H = ink.H });
                AnswerPlaced?.Invoke();
            }
            return;
        }
        if (_mode == "draft")
        {
            var box = _draft;
            _draft = null;
            _mode = "";
            InvalidateVisual();
            if (box == null || box.W < _row - 0.01 || box.H < _row - 0.01) return;
            if (_rects.Any(other => other.Sheet == CurrentId && Overlap(box, other)))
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

    bool SpanInside(LayoutBox host, Point a, Point b, out LayoutBox box)
    {
        box = new LayoutBox { Type = "libre" };
        var xs = ModuleXs().Where(x => x >= host.X - 0.2 && x + _row <= host.X + host.W + 0.2).ToList();
        var ys = ContentTops().Where(y => y >= host.Y - 0.2 && y + _row <= host.Y + host.H + 0.2).ToList();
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
        return box.X + box.W <= host.X + host.W + 0.2 && box.Y + box.H <= host.Y + host.H + 0.2;
    }

    static bool InsideBox(Point p, LayoutBox host) =>
        p.X >= host.X - 0.8 && p.X <= host.X + host.W + 0.8 && p.Y >= host.Y - 0.8 && p.Y <= host.Y + host.H + 0.8;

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
            Sheet = JsonRead.Str(node, "sheet"),
            AnswerH = JsonRead.Num(node, "answerH"),
        };
        if (node is JsonObject obj && obj["cols"] is JsonArray cols)
        {
            foreach (var col in cols)
            {
                if (col != null) box.Cols.Add(col.GetValue<int>());
            }
        }
        if (node is JsonObject source && source["parts"] is JsonArray parts)
        {
            foreach (var part in parts)
            {
                var kind = JsonRead.Str(part, "kind");
                if (kind is not ("texto" or "imagen" or "json" or "respuesta")) continue;
                box.Parts.Add(new LibrePart
                {
                    Kind = kind,
                    Body = JsonRead.Str(part, "body"),
                    Local = JsonRead.Str(part, "local"),
                    X = JsonRead.Num(part, "x"),
                    Y = JsonRead.Num(part, "y"),
                    W = JsonRead.Num(part, "w"),
                    H = JsonRead.Num(part, "h"),
                    PanX = JsonRead.Num(part, "panX"),
                    PanY = JsonRead.Num(part, "panY"),
                    Scale = JsonRead.Num(part, "scale"),
                });
            }
        }
        else if (box.Fill is "texto" or "imagen" or "json")
        {
            box.Parts.Add(new LibrePart { Kind = box.Fill, Body = box.Body });
        }
        return box;
    }

    bool OnSheet(LayoutBox? box)
    {
        if (box == null || CurrentKind == "evidencias") return false;
        if (box.Sheet.Length > 0 && box.Sheet != CurrentId) return false;
        if (CurrentKind == "clase" && box.Type is "pregunta" or "escribe" or "imagen") return false;
        return true;
    }

    ImageSource? DecodeLocal(string local)
    {
        var bytes = ReadBytes?.Invoke(local);
        if (bytes == null || bytes.Length == 0) return null;
        try
        {
            var image = new BitmapImage();
            using var stream = new MemoryStream(bytes);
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

    bool TrashHit(Point px)
    {
        foreach (var box in _rects)
        {
            if (!OnSheet(box) || box.Type == "imagen") continue;
            var zone = TrashZone(ToRect(box, SheetFrame()));
            if (!zone.Contains(px)) continue;
            _selected = box.Id;
            return true;
        }
        return false;
    }

    static Rect TrashZone(Rect rect) => new(rect.Right - 18, rect.Y + 2, 16, 16);

    int PhotoSlot(Point px)
    {
        var frame = SheetFrame();
        var frames = PhotoFrames();
        for (var i = 0; i < frames.Length; i++)
        {
            var rect = MmRect(frames[i], frame);
            var button = new Rect(rect.X + rect.Width / 2 - 14, rect.Y + rect.Height / 2 - 14, 28, 28);
            if (button.Contains(px)) return i;
        }
        return -1;
    }

    static Rect[] PhotoFrames()
    {
        const double margin = 10;
        const double gutter = 20;
        const double gap = 4;
        var colW = (InkSvg.PageW - 2 * margin - gutter) / 2;
        var maxY = InkSvg.PageH - margin;
        const double bodyY = 18;
        var rowH = (maxY - bodyY - gap * 2) / 3;
        var right = margin + colW + gutter;
        var frames = new Rect[6];
        var n = 0;
        foreach (var x in new[] { margin, right })
        {
            for (var i = 0; i < 3; i++)
                frames[n++] = new Rect(x, bodyY + i * (rowH + gap), colW, rowH);
        }
        return frames;
    }

    static Rect MmRect(Rect mm, Rect frame) => new(
        frame.X + mm.X / InkSvg.PageW * frame.Width,
        frame.Y + mm.Y / InkSvg.PageH * frame.Height,
        mm.Width / InkSvg.PageW * frame.Width,
        mm.Height / InkSvg.PageH * frame.Height);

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
                if (_rects.All(other => other.Sheet != CurrentId || !Overlap(box, other))) return box;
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
            if (!OnSheet(box)) continue;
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
                if (_rects[i].Sheet == _rects[j].Sheet && Overlap(_rects[i], _rects[j])) return true;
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
        if (CurrentKind == "evidencias")
        {
            PaintPhotos(dc, frame);
            return;
        }
        if (_paper != null) dc.DrawImage(_paper, frame);
        if (GridOn) DrawGrid(dc, frame);
        foreach (var box in _rects)
        {
            if (OnSheet(box)) PaintBox(dc, frame, box, box.Id == _selected);
        }
        if (_draft != null && _mode == "answer") PaintAnswerGuide(dc, frame, _draft);
        else if (_draft != null) PaintBox(dc, frame, _draft, true);
    }

    void PaintBox(DrawingContext dc, Rect frame, LayoutBox box, bool chosen)
    {
        var rect = ToRect(box, frame);
        var pen = new Pen(chosen ? Brushes.Black : new SolidColorBrush(Color.FromArgb(90, 0, 0, 0)), chosen ? 1.5 : 1);
        if (box.Type == "libre")
        {
            dc.DrawRectangle(Brushes.White, pen, rect);
            PaintLibre(dc, rect, box);
            PaintTrash(dc, rect);
            return;
        }
        dc.DrawRectangle(null, pen, rect);
        if (box.Type != "imagen") PaintTrash(dc, rect);
        if (!chosen || box.Type == "imagen") return;
        var cut = frame.Y + (box.Y + box.PromptH) / InkSvg.PageH * frame.Height;
        dc.DrawLine(new Pen(Brushes.Black, 1), new Point(rect.X, cut), new Point(rect.Right, cut));
    }

    void PaintLibre(DrawingContext dc, Rect rect, LayoutBox box)
    {
        var dpi = VisualTreeHelper.GetDpi(this).PixelsPerDip;
        var scale = rect.Height / Math.Max(0.01, box.H);
        var step = scale * (_row + _gap);
        var answer = box.AnswerH > 0 ? scale * box.AnswerH : 0;
        var bodyTop = rect.Y + step * 2;
        var bodyBottom = rect.Bottom - answer;
        if (answer > 1)
            dc.DrawLine(new Pen(Brushes.Black, 1), new Point(rect.X, bodyBottom), new Point(rect.Right, bodyBottom));
        var width = Math.Max(8, rect.Width - 28);
        foreach (var part in box.Parts)
        {
            if (part.Kind != "respuesta" || part.W <= 0 || part.H <= 0) continue;
            var sub = new Rect(
                rect.X + (part.X - box.X) / box.W * rect.Width,
                rect.Y + (part.Y - box.Y) / box.H * rect.Height,
                part.W / box.W * rect.Width,
                part.H / box.H * rect.Height);
            var dash = new Pen(Brushes.Black, 1.25) { DashStyle = DashStyles.Dash };
            dc.DrawRectangle(null, dash, sub);
        }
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
        var parts = box.Parts.Where(part => part.Kind == "imagen" ? part.Picture != null : part.Body.Length > 0).ToList();
        if (parts.Count == 0 || bodyBottom - bodyTop < 8) return;
        var slot = (bodyBottom - bodyTop) / parts.Count;
        for (var i = 0; i < parts.Count; i++)
        {
            var area = new Rect(rect.X + 4, bodyTop + i * slot, width, Math.Max(4, slot - 2));
            var part = parts[i];
            if (part.Kind == "imagen" && part.Picture != null)
            {
                var aspect = part.Picture.Width / Math.Max(1, part.Picture.Height);
                var boxAspect = area.Width / Math.Max(1, area.Height);
                double fitW;
                double fitH;
                if (aspect > boxAspect)
                {
                    fitW = area.Width;
                    fitH = area.Width / aspect;
                }
                else
                {
                    fitH = area.Height;
                    fitW = area.Height * aspect;
                }
                var zoom = part.Scale > 0 ? part.Scale : 1;
                fitW *= zoom;
                fitH *= zoom;
                var dest = new Rect(
                    area.X + (area.Width - fitW) / 2 + part.PanX * area.Width,
                    area.Y + (area.Height - fitH) / 2 + part.PanY * area.Height,
                    fitW,
                    fitH);
                dc.PushClip(new RectangleGeometry(area));
                dc.DrawImage(part.Picture, dest);
                dc.Pop();
                continue;
            }
            var line = new FormattedText(part.Body, CultureInfo.CurrentCulture, FlowDirection.LeftToRight, new Typeface("Segoe UI"), 11, Brushes.Black, dpi)
            {
                MaxTextWidth = area.Width,
                MaxTextHeight = area.Height,
                Trimming = TextTrimming.CharacterEllipsis,
            };
            dc.DrawText(line, area.Location);
        }
    }

    void PaintAnswerGuide(DrawingContext dc, Rect frame, LayoutBox box)
    {
        var rect = ToRect(box, frame);
        var dash = new Pen(Brushes.Black, 1.25) { DashStyle = DashStyles.Dash };
        dc.DrawRectangle(null, dash, rect);
    }

    static void PaintTrash(DrawingContext dc, Rect rect)
    {
        var zone = TrashZone(rect);
        dc.DrawRectangle(Brushes.White, new Pen(Brushes.Black, 1), zone);
        var dpi = 1.0;
        var mark = new FormattedText("×", CultureInfo.CurrentCulture, FlowDirection.LeftToRight, new Typeface("Segoe UI"), 12, Brushes.Black, dpi)
        {
            TextAlignment = TextAlignment.Center,
            MaxTextWidth = zone.Width,
        };
        dc.DrawText(mark, new Point(zone.X, zone.Y));
    }

    void PaintPhotos(DrawingContext dc, Rect frame)
    {
        var sheet = _sheets[_sheet];
        var frames = PhotoFrames();
        var dpi = VisualTreeHelper.GetDpi(this).PixelsPerDip;
        for (var i = 0; i < frames.Length; i++)
        {
            var rect = MmRect(frames[i], frame);
            dc.DrawRectangle(Brushes.White, new Pen(Brushes.Gray, 1), rect);
            if (sheet.Pictures[i] != null)
            {
                var picture = sheet.Pictures[i]!;
                var aspect = picture.Width / Math.Max(1, picture.Height);
                var boxAspect = rect.Width / Math.Max(1, rect.Height);
                Rect dest;
                if (aspect > boxAspect)
                {
                    var height = rect.Width / aspect;
                    dest = new Rect(rect.X, rect.Y + (rect.Height - height) / 2, rect.Width, height);
                }
                else
                {
                    var w = rect.Height * aspect;
                    dest = new Rect(rect.X + (rect.Width - w) / 2, rect.Y, w, rect.Height);
                }
                dc.PushClip(new RectangleGeometry(rect));
                dc.DrawImage(picture, dest);
                dc.Pop();
            }
            var button = new Rect(rect.X + rect.Width / 2 - 14, rect.Y + rect.Height / 2 - 14, 28, 28);
            dc.DrawRectangle(Brushes.White, new Pen(Brushes.Black, 1), button);
            var mark = new FormattedText("+", CultureInfo.CurrentCulture, FlowDirection.LeftToRight, new Typeface("Segoe UI"), 16, Brushes.Black, dpi)
            {
                TextAlignment = TextAlignment.Center,
                MaxTextWidth = button.Width,
            };
            dc.DrawText(mark, new Point(button.X, button.Y + 2));
        }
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
