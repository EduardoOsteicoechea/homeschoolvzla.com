using System.Globalization;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Documents;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Threading;
using Microsoft.Win32;

namespace Homeschool;

public sealed class EditorView : Grid, ILiveView, IPageTools
{
    bool Week11(string section) =>
        _target.Section == section && int.TryParse(_target.Day, out var day) && day is >= 51 and <= 55;

    readonly AppModel _model;
    readonly ClassTarget _target;
    readonly SheetSurface _sheet = new();
    readonly Grid _stage = new();
    readonly TextBlock _sync = new() { FontFamily = new FontFamily("Segoe MDL2 Assets"), FontSize = 16, HorizontalAlignment = HorizontalAlignment.Center };
    readonly TextBlock _syncCount = new() { FontSize = 11, HorizontalAlignment = HorizontalAlignment.Right };
    readonly TextBlock _balance = new() { FontSize = 11, TextWrapping = TextWrapping.Wrap, Width = 48, TextAlignment = TextAlignment.Center };
    readonly Border _zoom = new() { Background = Brushes.White, Visibility = Visibility.Collapsed };
    readonly StackPanel _side = new()
    {
        HorizontalAlignment = HorizontalAlignment.Right,
        VerticalAlignment = VerticalAlignment.Top,
        Margin = new Thickness(0, 91, 8, 0),
    };
    bool _pageFocus;
    Button _focusEnter = null!;
    readonly Border _board = new() { Background = Brushes.White, Visibility = Visibility.Collapsed };
    readonly Border _compare = new() { Margin = new Thickness(16), Background = Brushes.White, Visibility = Visibility.Collapsed };
    readonly Border _review = new() { HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center, Background = Brushes.White, Padding = new Thickness(16), Visibility = Visibility.Collapsed };
    int _page = 1;
    string _tool = "pan";
    string _brush = "Grafito";
    Button? _colorButton;
    Button? _penButton;
    Button? _eraseButton;
    Button? _thickButton;
    Border? _veil;
    SheetSurface? _zoomSheet;
    string _color = "#222222";
    double _strokeMm = 0.125;
    InkRoom? _room;
    readonly List<InkStroke> _saved = new();
    readonly List<InkStroke> _remote = new();
    readonly HashSet<string> _own = new();
    List<ActivityQuestion> _questions = new();
    int _zoomAt = -1;
    string _kind = "";

    public EditorView(AppModel model, ClassTarget target)
    {
        _model = model;
        _target = target;
        _page = target.Sheet;
        ClipToBounds = true;
        _stage.ClipToBounds = true;
        var sheetView = SheetSurface.WithBars(_sheet);
        _stage.Children.Add(sheetView);
        _stage.Children.Add(_zoom);
        _stage.Children.Add(_board);
        _stage.Children.Add(_compare);
        _stage.Children.Add(_review);
        Panel.SetZIndex(sheetView, 0);
        Panel.SetZIndex(_zoom, 2);
        Panel.SetZIndex(_board, 3);
        Panel.SetZIndex(_compare, 3);
        Panel.SetZIndex(_review, 4);
        _focusEnter = new Button
        {
            Content = "\uE70F",
            FontFamily = new FontFamily("Segoe MDL2 Assets"),
            FontSize = 28,
            Width = 75,
            Height = 75,
            Background = Brushes.Transparent,
            BorderThickness = new Thickness(0),
            Template = Chrome.Bare,
            HorizontalAlignment = HorizontalAlignment.Right,
            VerticalAlignment = VerticalAlignment.Top,
            Margin = new Thickness(0),
            ToolTip = "Editar",
        };
        _focusEnter.Click += (_, _) => EnterImmersive();
        _side.Children.Add(_focusEnter);
        Panel.SetZIndex(_side, 6);
        _stage.Children.Add(_side);
        Children.Add(_stage);
        _sheet.StrokeFinished += KeepStroke;
        _sheet.EraseFinished += CommitErase;
        _sheet.RegionHit += OpenZoom;
        _sheet.PhotoHit += AskPhoto;
        var timer = new DispatcherTimer { Interval = TimeSpan.FromSeconds(1) };
        timer.Tick += (_, _) => PaintSync();
        timer.Start();
        Unloaded += (_, _) => _room?.Close();
        LoadSheet();
        if (model.Role == "admin") _ = ShowBalanceAsync();
    }

    static string SheetGlyph(string kind) => kind switch
    {
        "clase" => "\uE8A5",
        "actividad" => "\uE70B",
        "evidencia" => "\uE722",
        _ => "\uE7C3",
    };

    static string SheetTip(int page, string kind)
    {
        var name = kind is "clase" or "actividad" or "evidencia" ? kind : "hoja";
        return "Hoja " + page + ", " + name;
    }

    void PaintSheetIcons()
    {
        while (_side.Children.Count > 1) _side.Children.RemoveAt(_side.Children.Count - 1);
        foreach (var index in SheetFiles.Indexes(_model.Store, _target.Student, _target.Day, _target.Section))
        {
            var page = index;
            var kind = SheetFiles.Kind(_model.Store, _target.Student, _target.Day, _target.Section, page);
            var button = BarIcon(SheetGlyph(kind), SheetTip(page, kind), () =>
            {
                if (page != _page) ChangeSheet(page);
            }, false);
            button.Margin = new Thickness(0, 8, 0, 0);
            if (page == _page)
            {
                button.FontWeight = FontWeights.Bold;
                button.BorderThickness = new Thickness(0, 0, 0, 3);
            }
            _side.Children.Add(button);
        }
    }

    UIElement StrokeWidthBar()
    {
        var label = new TextBlock
        {
            Text = MmLabel(_strokeMm) + " mm",
            VerticalAlignment = VerticalAlignment.Center,
            Margin = new Thickness(8, 0, 8, 0),
            MinWidth = 72,
        };
        var slider = new Slider
        {
            Minimum = 0.05,
            Maximum = 1,
            Value = _strokeMm,
            TickFrequency = 0.01,
            IsSnapToTickEnabled = true,
            VerticalAlignment = VerticalAlignment.Center,
            HorizontalAlignment = HorizontalAlignment.Stretch,
            Width = 360,
        };
        slider.ValueChanged += (_, e) =>
        {
            _strokeMm = Math.Round(e.NewValue, 2);
            label.Text = MmLabel(_strokeMm) + " mm";
            if (_thickButton != null) _thickButton.Content = MmLabel(_strokeMm);
            ApplyInk();
        };
        var row = new Grid { Margin = new Thickness(8, 4, 8, 4) };
        row.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
        row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        row.Children.Add(label);
        Grid.SetColumn(slider, 1);
        row.Children.Add(slider);
        return row;
    }

    static string MmLabel(double mm) => mm.ToString("0.###", CultureInfo.InvariantCulture).Replace('.', ',');

    public void Pull()
    {
        PaintSync();
        if (_model.ReviewOpen)
        {
            _review.Visibility = Visibility.Visible;
            _review.Child = new StackPanel
            {
                Children =
                {
                    new TextBlock { Text = _model.ReviewTitle, FontSize = 16 },
                    new TextBlock { Text = _model.ReviewStep, Margin = new Thickness(0, 8, 0, 0) },
                    new TextBlock { Text = _model.ReviewDone + " de " + _model.ReviewTotal, Margin = new Thickness(0, 8, 0, 0) },
                    Chrome.Word("Cancelar", _model.CancelReview),
                },
            };
        }
        else _review.Visibility = Visibility.Collapsed;
        if (_model.ClassCompare != null) ShowCompare();
        else _compare.Visibility = Visibility.Collapsed;
        if (_model.LastReading != null && _zoomAt >= 0) ShowZoom();
    }

    static void Release(FrameworkElement element)
    {
        switch (element.Parent)
        {
            case Panel panel:
                panel.Children.Remove(element);
                break;
            case ContentControl control:
                control.Content = null;
                break;
            case Decorator decorator:
                decorator.Child = null;
                break;
        }
    }

    public event Action? ToolsChanged;

    void NotifyTools() => ToolsChanged?.Invoke();

    public void FillTools(Panel host)
    {
        Release(_sync);
        Release(_syncCount);
        Release(_balance);
        host.Children.Clear();
        var review = Tool("Revisar la clase", () => _ = ReviewClassAsync());
        review.Background = new SolidColorBrush(Color.FromRgb(31, 122, 77));
        review.Foreground = Brushes.White;
        host.Children.Add(review);
        host.Children.Add(Tool("Pantalla completa", () =>
        {
            if (Window.GetWindow(this) is Window window)
                window.WindowState = window.WindowState == WindowState.Maximized ? WindowState.Normal : WindowState.Maximized;
        }));
        host.Children.Add(Tool("Mover", () => SetTool("pan"), _tool == "pan"));
        host.Children.Add(Tool("Imprimir", PrintWords));
        host.Children.Add(Tool("Criterios generales", () => CriteriaWindow("global")));
        host.Children.Add(Tool("Guardar en el servidor", () => _ = SaveAllAsync(merge: true)));
        host.Children.Add(Tool("Bajar del servidor", () => _ = PullServerAsync()));
        var sync = new Button
        {
            ToolTip = "Progreso de guardado",
            HorizontalAlignment = HorizontalAlignment.Stretch,
            HorizontalContentAlignment = HorizontalAlignment.Left,
            Background = Brushes.Transparent,
            BorderThickness = new Thickness(0),
            Template = Chrome.Bare,
            Margin = new Thickness(0, 4, 4, 0),
            Padding = new Thickness(8, 2, 8, 2),
        };
        var syncStack = new StackPanel { Orientation = Orientation.Horizontal };
        _sync.Margin = new Thickness(0, 0, 8, 0);
        syncStack.Children.Add(_sync);
        syncStack.Children.Add(_syncCount);
        sync.Content = syncStack;
        sync.Click += (_, _) => ShowProgress();
        host.Children.Add(sync);
        host.Children.Add(Tool("Lápiz", () =>
        {
            if (_zoomAt >= 0) SetTool("draw");
            else if (_questions.Count > 0) OpenZoom(0);
            else SetTool("draw");
            if (Window.GetWindow(this) is MainWindow window) window.CloseMenus();
        }, _tool == "draw"));
        host.Children.Add(Tool("Criterios de esta clase", () => CriteriaWindow("class")));
        host.Children.Add(Tool("Clases", () =>
        {
            _board.Visibility = _board.Visibility == Visibility.Visible ? Visibility.Collapsed : Visibility.Visible;
            if (_board.Visibility == Visibility.Visible) _board.Child = new ClasesView(_model);
        }));
        host.Children.Add(Tool("Comparación", () => _model.OpenClassCompare(_target.Day, _target.Section)));
        if (_model.Role == "admin")
        {
            _balance.Width = 240;
            host.Children.Add(_balance);
        }
        PaintSync();
    }

    public void FillCenter(Panel host)
    {
        host.Children.Clear();
        if (_zoomAt < 0) return;
        host.Children.Add(Tool("Deshacer", Undo));
        var question = Tool("Revisar la pregunta", () => _ = ReviewRegionAsync());
        question.Background = new SolidColorBrush(Color.FromRgb(31, 122, 77));
        question.Foreground = Brushes.White;
        host.Children.Add(question);
    }

    static Button Tool(string text, Action click, bool on = false)
    {
        var button = Chrome.Word(text, click, on: on, plain: true);
        button.HorizontalAlignment = HorizontalAlignment.Stretch;
        button.HorizontalContentAlignment = HorizontalAlignment.Left;
        return button;
    }

    void SetTool(string tool)
    {
        _tool = tool;
        _sheet.Tool = tool;
        if (_zoomSheet != null) _zoomSheet.Tool = tool;
        MarkTools();
        NotifyTools();
    }

    void ChangeSheet(int index)
    {
        var focus = _pageFocus;
        _room?.Close();
        _zoomAt = -1;
        _zoomSheet = null;
        _zoom.Visibility = Visibility.Collapsed;
        _page = index;
        _sheet.Fit();
        LoadSheet();
        NotifyTools();
        if (focus) ShowPageFocus();
    }

    void EnterImmersive()
    {
        SetTool("draw");
        if (_zoom.Visibility == Visibility.Visible) return;
        if (_kind == "actividad" && _questions.Count > 0) OpenZoom(0);
        else ShowPageFocus();
    }

    void LoadSheet()
    {
        _kind = SheetFiles.Kind(_model.Store, _target.Student, _target.Day, _target.Section, _page);
        _questions = SheetFiles.Questions(_model.Store, _target.Student, _target.Day, _target.Section)
            .Where(item => item.Sheet == _page).ToList();
        var background = SheetFiles.Background(_model.Store, _target.Student, _target.Day, _target.Section, _page);
        _saved.Clear();
        _saved.AddRange(InkSvg.Parse(SheetFiles.Ink(_model.Store, _target.Student, _target.Day, _target.Section, _page)));
        _sheet.Configure(background, _saved, _remote, _questions, _kind == "evidencia", _model.Dark, "Día " + _target.Day + " · " + Subjects.Label(_target.Section));
        var sidePhotos = Week11("cie") && _kind == "actividad";
        _sheet.SetSidePhotos(sidePhotos);
        if (_kind == "evidencia" || sidePhotos)
        {
            ShowLocalEvidence();
            var ticket = ++_photoTicket;
            _ = PullEvidenceAsync(ticket);
        }
        ApplyInk();
        _room?.Close();
        var target = _target with { Sheet = _page };
        _room = _model.JoinInk(target, OnRoom, () => Dispatcher.Invoke(() => _ = SaveAllAsync(merge: true)));
        PaintSheetIcons();
        TraceLog.Event("open", "d=" + _target.Day + " s=" + _target.Section + " sheet=" + _page + " kind=" + _kind);
    }

    void OnRoom(JsonObject message)
    {
        Dispatcher.Invoke(() =>
        {
            var op = message["op"]?.ToString() ?? "";
            var id = message["id"]?.ToString() ?? "";
            if (op == "hello")
            {
                if (JsonRead.Bool(message, "reload")) _ = PullServerAsync();
                var svg = JsonRead.Str(message, "svg");
                if (svg.Contains("<svg", StringComparison.OrdinalIgnoreCase))
                {
                    _saved.Clear();
                    _saved.AddRange(InkSvg.Parse(svg));
                    SheetFiles.WriteInk(_model.Store, _target.Student, _target.Day, _target.Section, _page, svg);
                    _sheet.InvalidateVisual();
                }
                return;
            }
            if (_own.Contains(id) && op is "begin" or "points" or "end" or "drop") return;
            if (op is "begin" or "points" or "end")
            {
                var stroke = _remote.FirstOrDefault(item => item.Id == id);
                if (stroke == null)
                {
                    stroke = new InkStroke
                    {
                        Id = id,
                        Color = JsonRead.Str(message, "color"),
                        Theme = JsonRead.Str(message, "theme"),
                        Width = JsonRead.Num(message, "width"),
                    };
                    if (stroke.Color.Length == 0) stroke.Color = "#222222";
                    if (stroke.Width <= 0) stroke.Width = InkSvg.StrokeWidthMm;
                    _remote.Add(stroke);
                }
                if (message["pts"] is JsonArray pts)
                {
                    foreach (var node in pts)
                    {
                        if (node is not JsonArray pair || pair.Count < 2) continue;
                        stroke.Points.Add(new InkPoint(pair[0]?.GetValue<double>() ?? 0, pair[1]?.GetValue<double>() ?? 0));
                    }
                }
                if (op == "end")
                {
                    _remote.Remove(stroke);
                    if (_saved.All(item => item.Id != stroke.Id)) _saved.Add(stroke);
                    SheetFiles.WriteInk(_model.Store, _target.Student, _target.Day, _target.Section, _page, InkSvg.Serialize(_saved));
                }
            }
            else if (op == "drop")
            {
                _remote.RemoveAll(item => item.Id == id);
                _saved.RemoveAll(item => item.Id == id);
            }
            else if (op == "erase" && message["pts"] is JsonArray hits)
            {
                var points = new List<InkPoint>();
                foreach (var node in hits)
                {
                    if (node is JsonArray pair && pair.Count >= 2)
                        points.Add(new InkPoint(pair[0]?.GetValue<double>() ?? 0, pair[1]?.GetValue<double>() ?? 0));
                }
                var radius = JsonRead.Num(message, "radius");
                if (radius <= 0) radius = InkSvg.EraserMm;
                _saved.RemoveAll(item => InkSvg.Near(item, points, radius));
                _remote.RemoveAll(item => InkSvg.Near(item, points, radius));
            }
            _sheet.InvalidateVisual();
        });
    }

    void KeepStroke(InkStroke stroke)
    {
        stroke.Id = InkSvg.NewId();
        stroke.Color = _color;
        stroke.Theme = _model.Dark ? "dark" : "light";
        stroke.Width = _strokeMm;
        var simple = InkSvg.Simplify(stroke.Points, InkSvg.EpsMm);
        stroke.Points.Clear();
        stroke.Points.AddRange(simple);
        _saved.Add(stroke);
        _own.Add(stroke.Id);
        _room?.Offer(StrokeMessage("begin", stroke));
        _room?.OfferTracked(StrokeMessage("end", stroke));
        SheetFiles.WriteInk(_model.Store, _target.Student, _target.Day, _target.Section, _page, InkSvg.Serialize(_saved));
        if (_room is not { Live: true }) _ = SaveAllAsync(merge: true);
    }

    void CommitErase(List<InkPoint> hits)
    {
        if (hits.Count == 0) return;
        var removed = _saved.RemoveAll(item => InkSvg.Near(item, hits, InkSvg.EraserMm));
        _remote.RemoveAll(item => InkSvg.Near(item, hits, InkSvg.EraserMm));
        var pts = new JsonArray();
        foreach (var hit in hits) pts.Add(new JsonArray(Math.Round(hit.X, 2), Math.Round(hit.Y, 2)));
        _room?.OfferTracked(new JsonObject { ["op"] = "erase", ["pts"] = pts, ["radius"] = InkSvg.EraserMm });
        if (removed > 0)
        {
            SheetFiles.WriteInk(_model.Store, _target.Student, _target.Day, _target.Section, _page, InkSvg.Serialize(_saved));
            if (_room is not { Live: true }) _ = SaveAllAsync(merge: false);
        }
        _sheet.InvalidateVisual();
    }

    void Undo()
    {
        if (_saved.Count == 0) return;
        var last = _saved[^1];
        _saved.RemoveAt(_saved.Count - 1);
        if (last.Id.Length > 0)
            _room?.Offer(new JsonObject { ["op"] = "drop", ["id"] = last.Id });
        SheetFiles.WriteInk(_model.Store, _target.Student, _target.Day, _target.Section, _page, InkSvg.Serialize(_saved));
        _sheet.InvalidateVisual();
    }

    async Task SaveAllAsync(bool merge)
    {
        var svg = InkSvg.Serialize(_saved);
        var ok = await _model.PublishInkAsync(_target with { Sheet = _page }, svg, merge);
        _model.Notice = ok ? "Guardado en el servidor." : "Sin red. Quedó en la cola.";
        _model.Touch();
    }

    async Task PullServerAsync()
    {
        var svg = await _model.PullPublishedAsync(_target with { Sheet = _page });
        if (!svg.Contains("<svg", StringComparison.OrdinalIgnoreCase)) return;
        _saved.Clear();
        _saved.AddRange(InkSvg.Parse(svg));
        SheetFiles.WriteInk(_model.Store, _target.Student, _target.Day, _target.Section, _page, svg);
        _sheet.InvalidateVisual();
    }

    void OpenZoom(int index)
    {
        if (_kind != "actividad" || index < 0 || index >= _questions.Count) return;
        _zoomAt = index;
        ShowZoom();
    }

    void ShowPageFocus()
    {
        _pageFocus = true;
        var pages = SheetFiles.Indexes(_model.Store, _target.Student, _target.Day, _target.Section);
        if (pages.Count == 0) pages.Add(_page);
        var at = Math.Max(0, pages.IndexOf(_page));
        var stack = new Grid();
        stack.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        stack.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
        var prev = BarIcon("\uE76B", "Anterior", () => { if (at > 0) ChangeSheet(pages[at - 1]); }, false);
        prev.IsEnabled = at > 0;
        var next = BarIcon("\uE76C", "Siguiente", () => { if (at < pages.Count - 1) ChangeSheet(pages[at + 1]); }, false);
        next.IsEnabled = at < pages.Count - 1;
        var bar = FocusBar(prev, (at + 1) + " de " + pages.Count, next, () => _ = ReviewClassAsync());
        Grid.SetRow(bar, 0);
        stack.Children.Add(bar);
        var surface = new SheetSurface { Tool = _tool };
        _zoomSheet = surface;
        surface.Configure(SheetFiles.Background(_model.Store, _target.Student, _target.Day, _target.Section, _page), _saved, _remote, _questions, _kind == "evidencia", _model.Dark, "");
        ApplyInk();
        surface.StrokeFinished += KeepStroke;
        surface.EraseFinished += CommitErase;
        var bars = SheetSurface.WithBars(surface);
        Grid.SetRow(bars, 1);
        stack.Children.Add(bars);
        stack.Children.Add(CloseButton("Cerrar"));
        _veil = new Border { Background = new SolidColorBrush(Color.FromArgb(48, 0, 0, 0)), Visibility = Visibility.Collapsed };
        _veil.MouseLeftButtonDown += (_, e) =>
        {
            if (e.OriginalSource == _veil) _veil.Visibility = Visibility.Collapsed;
        };
        Grid.SetRowSpan(_veil, 2);
        Panel.SetZIndex(_veil, 5);
        stack.Children.Add(_veil);
        _zoom.Child = stack;
        _zoom.HorizontalAlignment = HorizontalAlignment.Stretch;
        _zoom.VerticalAlignment = VerticalAlignment.Stretch;
        _zoom.Visibility = Visibility.Visible;
        _zoom.BorderThickness = new Thickness(0);
        _sheet.IsHitTestVisible = false;
        _side.Visibility = Visibility.Collapsed;
        Panel.SetZIndex(_zoom, 2);
    }

    void ShowZoom()
    {
        var region = _questions[_zoomAt];
        var stack = new Grid();
        stack.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        stack.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
        var prev = BarIcon("\uE76B", "Anterior", () => OpenZoom(_zoomAt - 1), false);
        prev.IsEnabled = _zoomAt > 0;
        var next = BarIcon("\uE76C", "Siguiente", () => OpenZoom(_zoomAt + 1), false);
        next.IsEnabled = _zoomAt < _questions.Count - 1;
        var bar = FocusBar(prev, (_zoomAt + 1) + " de " + _questions.Count, next, () => _ = ReviewRegionAsync());
        Grid.SetRow(bar, 0);
        stack.Children.Add(bar);
        var surface = new SheetSurface { Tool = _tool, IsZoom = true, Zoom = region };
        _zoomSheet = surface;
        surface.Configure(SheetFiles.Background(_model.Store, _target.Student, _target.Day, _target.Section, _page), _saved, _remote, _questions, false, _model.Dark, "");
        ApplyInk();
        surface.StrokeFinished += KeepStroke;
        surface.EraseFinished += CommitErase;
        var bars = SheetSurface.WithBars(surface);
        Grid.SetRow(bars, 1);
        stack.Children.Add(bars);
        if (_model.LastReading is { } reading && reading.Key == region.Sheet + ":" + region.Id)
        {
            stack.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            var note = new StackPanel { Margin = new Thickness(8) };
            note.Children.Add(new TextBlock
            {
                Text = "Te quedó en " + reading.Score + " de 100. " + reading.Narration,
                TextWrapping = TextWrapping.Wrap,
            });
            note.Children.Add(Chrome.Word("Copiar el proceso", () =>
            {
                var log = reading.Steps.Trim();
                if (log.Length == 0) log = "No hay pasos guardados de esta revisión.";
                Clipboard.SetText(log);
                _model.Notice = "Copiado";
                _model.Touch();
            }));
            Grid.SetRow(note, 2);
            stack.Children.Add(note);
        }
        stack.Children.Add(CloseButton("Cerrar pregunta"));
        _veil = new Border
        {
            Background = new SolidColorBrush(Color.FromArgb(48, 0, 0, 0)),
            Visibility = Visibility.Collapsed,
        };
        _veil.MouseLeftButtonDown += (_, e) =>
        {
            if (e.OriginalSource != _veil) return;
            _veil.Visibility = Visibility.Collapsed;
        };
        Grid.SetRowSpan(_veil, 3);
        Panel.SetZIndex(_veil, 5);
        stack.Children.Add(_veil);
        _zoom.Child = stack;
        _zoom.HorizontalAlignment = HorizontalAlignment.Stretch;
        _zoom.VerticalAlignment = VerticalAlignment.Stretch;
        _zoom.Visibility = Visibility.Visible;
        _zoom.BorderThickness = new Thickness(0);
        _sheet.IsHitTestVisible = false;
        _side.Visibility = Visibility.Collapsed;
        Panel.SetZIndex(_zoom, 2);
        NotifyTools();
    }

    void CloseZoom()
    {
        _zoomAt = -1;
        _pageFocus = false;
        _colorButton = null;
        _penButton = null;
        _eraseButton = null;
        _thickButton = null;
        _veil = null;
        _zoomSheet = null;
        _zoom.Visibility = Visibility.Collapsed;
        _zoom.Child = null;
        _sheet.IsHitTestVisible = true;
        _side.Visibility = Visibility.Visible;
        NotifyTools();
    }

    Button BarIcon(string glyph, string tip, Action click, bool gap)
    {
        var button = new Button
        {
            Content = glyph,
            FontFamily = new FontFamily("Segoe MDL2 Assets"),
            FontSize = 28,
            Width = 75,
            Height = 75,
            Margin = new Thickness(gap ? 8 : 0, 0, 0, 0),
            Padding = new Thickness(0),
            HorizontalContentAlignment = HorizontalAlignment.Center,
            VerticalContentAlignment = VerticalAlignment.Center,
            ToolTip = tip,
            Background = Brushes.Transparent,
            BorderBrush = Brushes.Black,
            BorderThickness = new Thickness(0),
            Template = Chrome.Bare,
        };
        button.Click += (_, _) => click();
        return button;
    }

    UIElement FocusBar(Button prev, string count, Button next, Action review)
    {
        if (!prev.IsEnabled) prev.Opacity = 0.35;
        if (!next.IsEnabled) next.Opacity = 0.35;
        var pager = new StackPanel { Orientation = Orientation.Horizontal, VerticalAlignment = VerticalAlignment.Center };
        pager.Children.Add(prev);
        pager.Children.Add(new Border
        {
            Width = 108,
            Height = 75,
            Child = new TextBlock
            {
                Text = count,
                FontSize = 20,
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
            },
        });
        pager.Children.Add(next);
        _penButton = BarIcon("\uE70F", "Lápiz", () => SetTool("draw"), false);
        _colorButton = BarIcon("\uE8D4", "Color", OpenColor, true);
        _colorButton.Foreground = InkColor();
        _colorButton.BorderBrush = InkColor();
        _eraseButton = BarIcon("\uE75C", "Goma", () => SetTool("erase"), true);
        var brush = BarIcon("\uE76D", "Trazo", OpenBrush, true);
        _thickButton = BarIcon(MmLabel(_strokeMm), "Grosor", OpenThickness, true);
        _thickButton.FontFamily = new FontFamily("Segoe UI");
        _thickButton.FontSize = 16;
        var ai = BarIcon("AI", _zoomAt >= 0 ? "Revisar la pregunta" : "Revisar la clase", review, true);
        ai.FontFamily = new FontFamily("Segoe UI");
        ai.FontSize = 22;
        ai.FontWeight = FontWeights.Bold;
        ai.Foreground = new SolidColorBrush(Color.FromRgb(31, 122, 77));
        var actions = new StackPanel
        {
            Orientation = Orientation.Horizontal,
            VerticalAlignment = VerticalAlignment.Center,
            Margin = new Thickness(8, 0, 0, 0),
        };
        actions.Children.Add(_penButton);
        actions.Children.Add(_colorButton);
        actions.Children.Add(_eraseButton);
        actions.Children.Add(brush);
        actions.Children.Add(_thickButton);
        actions.Children.Add(ai);
        MarkTools();
        var row = new StackPanel { Orientation = Orientation.Horizontal };
        row.Children.Add(pager);
        row.Children.Add(actions);
        return new ScrollViewer
        {
            Content = row,
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Disabled,
            HorizontalAlignment = HorizontalAlignment.Stretch,
            VerticalAlignment = VerticalAlignment.Top,
            Margin = new Thickness(8, 8, 174, 0),
        };
    }

    Button CloseButton(string tip)
    {
        var close = new Button
        {
            Content = "\uE8BB",
            FontFamily = new FontFamily("Segoe MDL2 Assets"),
            FontSize = 28,
            Width = 75,
            Height = 75,
            Padding = new Thickness(0),
            HorizontalContentAlignment = HorizontalAlignment.Center,
            VerticalContentAlignment = VerticalAlignment.Center,
            Foreground = Brushes.White,
            Background = new SolidColorBrush(Color.FromRgb(176, 32, 32)),
            BorderThickness = new Thickness(0),
            Template = Chrome.Bare,
            HorizontalAlignment = HorizontalAlignment.Right,
            VerticalAlignment = VerticalAlignment.Top,
            Margin = new Thickness(0, 8, 91, 0),
            ToolTip = tip,
        };
        close.Click += (_, _) => CloseZoom();
        Panel.SetZIndex(close, 6);
        return close;
    }

    void MarkTools()
    {
        void Mark(Button? button, bool on)
        {
            if (button == null) return;
            button.FontWeight = on ? FontWeights.Bold : FontWeights.Normal;
            button.BorderThickness = new Thickness(0, 0, 0, on ? 3 : 0);
        }
        Mark(_penButton, _tool == "draw");
        Mark(_eraseButton, _tool == "erase");
    }

    void OpenColor()
    {
        var list = new StackPanel();
        foreach (var hex in new[] { "#222222", "#1D4E89", "#9B2C2C", "#1F7A4D" })
        {
            var pick = hex;
            var swatch = new Button
            {
                Width = 160,
                Height = 36,
                Margin = new Thickness(0, 4, 0, 0),
                Background = (Brush)new BrushConverter().ConvertFromString(pick)!,
                BorderBrush = pick == _color ? Brushes.Black : Brushes.Gray,
                BorderThickness = new Thickness(pick == _color ? 3 : 1),
                ToolTip = pick,
            };
            swatch.Click += (_, _) =>
            {
                _color = pick;
                if (_colorButton != null)
                {
                    _colorButton.Foreground = InkColor();
                    _colorButton.BorderBrush = InkColor();
                }
                ApplyInk();
                if (_veil != null) _veil.Visibility = Visibility.Collapsed;
            };
            list.Children.Add(swatch);
        }
        ShowPicker(list);
    }

    void OpenBrush()
    {
        var list = new StackPanel();
        foreach (var name in new[] { "Grafito", "Aspersor", "Pincel", "Pluma" })
        {
            var brush = name;
            list.Children.Add(Chrome.Word(brush, () =>
            {
                _brush = brush;
                if (_veil != null) _veil.Visibility = Visibility.Collapsed;
            }, on: _brush == brush, plain: true));
        }
        ShowPicker(list);
    }

    void OpenThickness()
    {
        ShowPicker(StrokeWidthBar());
    }

    void ShowPicker(UIElement card)
    {
        if (_veil == null) return;
        _veil.Child = new Border
        {
            Background = Brushes.White,
            Padding = new Thickness(16),
            HorizontalAlignment = HorizontalAlignment.Center,
            VerticalAlignment = VerticalAlignment.Center,
            Child = card,
        };
        _veil.Visibility = Visibility.Visible;
    }

    void CycleColor()
    {
        _color = _color switch
        {
            "#222222" => "#1D4E89",
            "#1D4E89" => "#9B2C2C",
            "#9B2C2C" => "#1F7A4D",
            _ => "#222222",
        };
        if (_colorButton != null)
        {
            var ink = InkColor();
            _colorButton.Foreground = ink;
            _colorButton.BorderBrush = ink;
        }
        ApplyInk();
        NotifyTools();
    }

    void ApplyInk()
    {
        _sheet.UseInk(_color, _strokeMm);
        _zoomSheet?.UseInk(_color, _strokeMm);
    }

    Brush InkColor()
    {
        try
        {
            var brush = (Brush)new BrushConverter().ConvertFromString(_color)!;
            if (brush.CanFreeze) brush.Freeze();
            return brush;
        }
        catch (FormatException)
        {
            return Brushes.Black;
        }
    }

    async Task ReviewClassAsync()
    {
        var pages = new List<byte[]>();
        var indexes = SheetFiles.ActivitySheets(_model.Store, _target.Student, _target.Day, _target.Section);
        foreach (var index in indexes)
        {
            var bg = SheetFiles.Background(_model.Store, _target.Student, _target.Day, _target.Section, index);
            var ink = index == _page ? _saved : InkSvg.Parse(SheetFiles.Ink(_model.Store, _target.Student, _target.Day, _target.Section, index));
            var png = SheetRaster.PagePng(bg, ink, _model.Dark);
            if (png != null) pages.Add(png);
        }
        _model.ReviewPages(_target with { Sheet = _page }, pages);
    }

    async Task ReviewRegionAsync()
    {
        if (_zoomAt < 0) return;
        var region = _questions[_zoomAt];
        var bg = SheetFiles.Background(_model.Store, _target.Student, _target.Day, _target.Section, _page);
        var png = SheetRaster.RegionPng(bg, _saved, _model.Dark, region.X, region.Y, region.W, region.H);
        if (png == null) return;
        _model.ReviewRegion(_target with { Sheet = _page }, region, png, region.Sheet + ":" + region.Id);
        await Task.CompletedTask;
    }

    int _photoTicket;

    void ShowLocalEvidence()
    {
        for (var slot = 0; slot < 6; slot++)
        {
            var local = SheetFiles.ReadEvidence(_model.Store, _target.Student, _target.Day, _target.Section, slot);
            _sheet.SetPhoto(slot, local.Bytes == null ? null : SheetRaster.FromBytes(local.Bytes));
        }
    }

    void PlacePhoto(int slot, byte[] bytes)
    {
        ImageSource? image;
        try { image = SheetRaster.FromBytes(bytes); }
        catch { image = null; }
        if (image == null && Week11("ia"))
            image = SheetSurface.EvidenceMark(bytes);
        if (image == null)
        {
            _model.Notice = "No se pudo leer el archivo.";
            _model.Touch();
            return;
        }
        void show() => _sheet.SetPhoto(slot, image);
        if (Dispatcher.CheckAccess()) show();
        else Dispatcher.Invoke(show);
        try
        {
            SheetFiles.WriteEvidence(_model.Store, _target.Student, _target.Day, _target.Section, slot, "local", bytes);
        }
        catch
        {
            _model.Notice = "La imagen está en el recuadro. No se pudo guardar.";
            _model.Touch();
            return;
        }
        _model.QueuePhoto(bytes, _target.Student, _target.Day, _target.Section, slot);
    }

    async Task PullEvidenceAsync(int ticket)
    {
        var day = _target.Day;
        var section = _target.Section;
        var student = _target.Student;
        var page = _page;
        var remote = await _model.Api.GetQueryAsync("/api/eoschool/curriculum/homework", new Dictionary<string, string>
        {
            ["studentKey"] = student,
            ["planDay"] = day,
            ["section"] = section,
        });
        if (!remote.Ok || ticket != _photoTicket) return;
        var photos = JsonRead.Array(JsonRead.Object(remote.Body), "photos");
        for (var slot = 0; slot < 6; slot++)
        {
            if (ticket != _photoTicket || _page != page || _target.Day != day) return;
            var server = "";
            if (photos != null && slot < photos.Count && photos[slot] != null)
            {
                try { server = photos[slot]!.GetValue<string>(); }
                catch { server = ""; }
            }
            var local = SheetFiles.ReadEvidence(_model.Store, student, day, section, slot);
            if (server.Length == 0)
            {
                if (local.Name.StartsWith("p", StringComparison.Ordinal) && local.Name.EndsWith(".webp", StringComparison.Ordinal))
                {
                    SheetFiles.ClearEvidence(_model.Store, student, day, section, slot);
                    await Dispatcher.InvokeAsync(() => _sheet.SetPhoto(slot, null));
                }
                continue;
            }
            if (local.Name == server && local.Bytes is { Length: > 0 }) continue;
            var bytes = await _model.Api.GetBytesAsync("/api/eoschool/curriculum/activities/photo", new Dictionary<string, string>
            {
                ["studentKey"] = student,
                ["dayId"] = SheetFiles.DayId(day),
                ["sectionId"] = section,
                ["name"] = server,
            });
            if (bytes is not { Length: > 0 } || ticket != _photoTicket) continue;
            ImageSource? marked = null;
            try { marked = SheetRaster.FromBytes(bytes); }
            catch { marked = null; }
            if (marked == null) marked = SheetSurface.EvidenceMark(bytes);
            if (marked == null) continue;
            var show = marked;
            SheetFiles.WriteEvidence(_model.Store, student, day, section, slot, server, bytes);
            await Dispatcher.InvokeAsync(() =>
            {
                if (ticket == _photoTicket && _page == page) _sheet.SetPhoto(slot, show);
            });
        }
    }

    void AskPhoto(int slot)
    {
        if (slot < 0 || slot > 5 || _sheet.PhotoFilled(slot)) return;
        Dispatcher.BeginInvoke(new Action(() => ChoosePhoto(slot)), DispatcherPriority.ApplicationIdle);
    }

    void ChoosePhoto(int slot)
    {
        if (slot < 0 || slot > 5 || _sheet.PhotoFilled(slot)) return;
        var owner = Window.GetWindow(this);
        var dialog = new Window
        {
            Title = Week11("ia") ? "Cargar evidencia" : "Cargar imagen",
            Width = 360,
            SizeToContent = SizeToContent.Height,
            ResizeMode = ResizeMode.NoResize,
            Owner = owner,
            WindowStartupLocation = WindowStartupLocation.CenterOwner,
        };
        var stack = new StackPanel { Margin = new Thickness(16) };
        stack.Children.Add(Chrome.Word("Cargar del dispositivo", () =>
        {
            dialog.Close();
            LoadPhotoFromFile(slot, owner);
        }));
        stack.Children.Add(Chrome.Word("Tomar foto", () =>
        {
            dialog.Close();
            _ = LoadPhotoFromCamera(slot);
        }));
        stack.Children.Add(Chrome.Word("Cerrar", dialog.Close));
        dialog.Content = stack;
        dialog.ShowDialog();
    }

    void LoadPhotoFromFile(int slot, Window? owner)
    {
        var lego = Week11("ia");
        var pick = new OpenFileDialog { Filter = lego ? "Evidencia|*.png;*.jpg;*.jpeg;*.webp;*.bmp;*.mp4;*.webm;*.blend" : "Imágenes|*.png;*.jpg;*.jpeg;*.webp;*.bmp" };
        bool? ok;
        try
        {
            ok = owner == null ? pick.ShowDialog() : pick.ShowDialog(owner);
        }
        catch
        {
            _model.Notice = "No se pudo abrir el archivo.";
            _model.Touch();
            return;
        }
        if (ok != true || string.IsNullOrWhiteSpace(pick.FileName)) return;
        try
        {
            PlacePhoto(slot, File.ReadAllBytes(pick.FileName));
        }
        catch
        {
            _model.Notice = "No se pudo leer la imagen.";
            _model.Touch();
        }
    }

    async Task LoadPhotoFromCamera(int slot)
    {
        try
        {
            var bytes = await CameraGrab.TakeJpegAsync();
            if (bytes == null)
            {
                _model.Notice = "No se pudo usar la cámara.";
                _model.Touch();
                return;
            }
            PlacePhoto(slot, bytes);
        }
        catch
        {
            _model.Notice = "No se pudo usar la cámara.";
            _model.Touch();
        }
    }

    void PrintWords()
    {
        var svg = SheetFiles.Background(_model.Store, _target.Student, _target.Day, _target.Section, _page);
        var words = string.Join(Environment.NewLine, Regex.Matches(svg, ">([^<]{2,})<").Select(match => match.Groups[1].Value.Trim()).Where(line => line.Length > 0));
        if (words.Length == 0) return;
        var doc = new FlowDocument(new Paragraph(new Run(words))) { PagePadding = new Thickness(48), FontSize = 14 };
        var print = new PrintDialog();
        if (print.ShowDialog() == true) print.PrintDocument(((IDocumentPaginatorSource)doc).DocumentPaginator, "Hoja");
    }

    void CriteriaWindow(string scope)
    {
        var window = new Window
        {
            Title = scope == "class" ? "Criterios de esta clase" : "Criterios generales",
            Width = 520,
            Height = 420,
            Owner = Window.GetWindow(this),
        };
        var box = new TextBox { AcceptsReturn = true, TextWrapping = TextWrapping.Wrap, VerticalScrollBarVisibility = ScrollBarVisibility.Auto, Margin = new Thickness(12) };
        window.Content = new DockPanel();
        var save = Chrome.Word("Guardar", async () =>
        {
            var lines = box.Text.Split('\n').Select(line => line.Trim()).Where(line => line.Length > 0).ToList();
            if (scope == "class") await _model.SaveClassCriteriaAsync(_target.Day, _target.Section, lines);
            else
            {
                var doc = JsonRead.Object(_model.CriteriaText) ?? new JsonObject { ["grade"] = "3er-grado", ["global"] = new JsonArray(), ["sections"] = new JsonObject() };
                var array = new JsonArray();
                foreach (var line in lines) array.Add(line);
                doc["global"] = array;
                doc["grade"] = "3er-grado";
                _model.SaveCriteria(doc.ToJsonString());
            }
            window.Close();
        });
        DockPanel.SetDock(save, Dock.Bottom);
        ((DockPanel)window.Content).Children.Add(save);
        ((DockPanel)window.Content).Children.Add(box);
        window.Loaded += async (_, _) =>
        {
            if (scope == "class")
            {
                var raw = await _model.ClassCriteriaAsync(_target.Day, _target.Section);
                var obj = JsonRead.Object(raw);
                if (obj?["lines"] is JsonArray lines)
                    box.Text = string.Join(Environment.NewLine, lines.Select(line => line?.ToString() ?? ""));
            }
            else
            {
                var raw = await _model.CriteriaDocumentAsync();
                var obj = JsonRead.Object(raw);
                if (obj?["global"] is JsonArray lines)
                    box.Text = string.Join(Environment.NewLine, lines.Select(line => line?.ToString() ?? ""));
            }
        };
        window.ShowDialog();
    }

    void ShowCompare()
    {
        var row = _model.ClassCompare;
        if (row == null) return;
        var line = new StackPanel { Orientation = Orientation.Horizontal };
        line.Children.Add(new TextBlock { Text = _model.ClassCompareTitle, Margin = new Thickness(8), FontWeight = FontWeights.Bold });
        line.Children.Add(Chrome.Word("Cerrar", _model.CloseClassCompare));
        var places = new StackPanel { Orientation = Orientation.Horizontal };
        foreach (var place in row.Places)
        {
            places.Children.Add(new Border
            {
                Width = 220,
                Margin = new Thickness(8),
                Padding = new Thickness(8),
                BorderBrush = Brushes.Gray,
                BorderThickness = new Thickness(1),
                Child = new TextBlock { Text = place.Title + "\n" + place.Fit + "\n" + place.Text, TextWrapping = TextWrapping.Wrap },
            });
        }
        if (row.Lesson is { } lesson) places.Children.Add(Chrome.ComparisonLesson(lesson));
        var stack = new DockPanel();
        DockPanel.SetDock(line, Dock.Top);
        stack.Children.Add(line);
        stack.Children.Add(new ScrollViewer { Content = places, HorizontalScrollBarVisibility = ScrollBarVisibility.Auto, VerticalScrollBarVisibility = ScrollBarVisibility.Auto });
        _compare.Child = stack;
        _compare.Visibility = Visibility.Visible;
    }

    void ShowProgress()
    {
        var waiting = (_room?.Waiting ?? 0) + _model.Queue.Count;
        MessageBox.Show(waiting == 0 ? "No hay envíos pendientes." : waiting + " cambios pendientes.", "Progreso de guardado");
    }

    void PaintSync()
    {
        var waiting = (_room?.Waiting ?? 0) + _model.Queue.Count;
        var live = _room?.Live == true;
        _syncCount.Text = waiting.ToString(CultureInfo.InvariantCulture);
        if (live && waiting == 0)
        {
            _sync.Text = "\uE73E";
            _sync.Foreground = new SolidColorBrush(Color.FromRgb(31, 122, 77));
            _sync.ToolTip = "Al día";
        }
        else if (waiting > 0 && live)
        {
            _sync.Text = "\uE895";
            _sync.Foreground = new SolidColorBrush(Color.FromRgb(138, 90, 18));
            _sync.ToolTip = "Guardando";
        }
        else if (waiting > 0 || _room == null)
        {
            _sync.Text = "\uE8D7";
            _sync.Foreground = new SolidColorBrush(Color.FromRgb(155, 44, 44));
            _sync.ToolTip = "Sin red";
        }
        else
        {
            _sync.Text = "\uE753";
            _sync.Foreground = new SolidColorBrush(Color.FromRgb(107, 101, 96));
            _sync.ToolTip = "Conectando";
        }
    }

    async Task ShowBalanceAsync()
    {
        _balance.Text = await _model.DeepSeekAsync();
    }

    static JsonObject StrokeMessage(string op, InkStroke stroke)
    {
        var message = new JsonObject
        {
            ["op"] = op,
            ["id"] = stroke.Id,
            ["color"] = stroke.Color,
            ["width"] = stroke.Width,
            ["theme"] = stroke.Theme,
        };
        if (op == "end")
        {
            var pts = new JsonArray();
            foreach (var point in stroke.Points)
                pts.Add(new JsonArray(Math.Round(point.X, 2), Math.Round(point.Y, 2)));
            message["pts"] = pts;
        }
        return message;
    }
}

public sealed class SheetSurface : FrameworkElement
{
    public string Tool { get; set; } = "pan";
    public string InkColor { get; private set; } = "#222222";
    public double InkWidth { get; private set; } = 0.125;
    public bool Expanded { get; set; }
    public bool IsZoom { get; set; }
    public ActivityQuestion? Zoom { get; set; }
    public event Action<InkStroke>? StrokeFinished;
    public event Action<List<InkPoint>>? EraseFinished;
    public event Action<int>? RegionHit;
    public event Action<int>? PhotoHit;

    string _background = "";
    ImageSource? _paper;
    int _paperPx;
    string _paperKey = "";
    bool _paperIsRegion;
    List<InkStroke> _saved = new();
    List<InkStroke> _remote = new();
    List<ActivityQuestion> _questions = new();
    bool _photo;
    bool _sidePhotos;

    public void SetSidePhotos(bool on)
    {
        _sidePhotos = on;
        InvalidateVisual();
    }
    readonly ImageSource?[] _photos = new ImageSource?[6];
    bool _dark;
    string _missing = "";
    InkStroke? _live;
    readonly List<InkPoint> _erase = new();
    Point _pan;
    double _scale = 1;
    Point _last;
    Point _downAt;
    bool _pen;
    bool _drag;
    bool _stopInk;
    ScrollViewer? _view;
    Size _viewport;

    public SheetSurface()
    {
        Focusable = true;
        ClipToBounds = true;
        HorizontalAlignment = HorizontalAlignment.Center;
        VerticalAlignment = VerticalAlignment.Center;
        SizeChanged += (_, _) => InvalidateVisual();
    }

    public static ScrollViewer WithBars(SheetSurface sheet)
    {
        var view = new ScrollViewer
        {
            Content = sheet,
            HorizontalScrollBarVisibility = ScrollBarVisibility.Auto,
            VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
            Focusable = false,
        };
        sheet._view = view;
        view.SizeChanged += (_, _) => sheet.NoteViewport();
        view.Loaded += (_, _) => sheet.NoteViewport();
        view.PreviewMouseWheel += (_, e) =>
        {
            sheet.ZoomWheel(e.GetPosition(sheet), e.Delta);
            e.Handled = true;
        };
        return view;
    }

    public void Fit()
    {
        _scale = 1;
        _pan = new Point();
        ApplyBars();
        InvalidateMeasure();
        InvalidateVisual();
        _view?.ScrollToHorizontalOffset(0);
        _view?.ScrollToVerticalOffset(0);
    }

    void NoteViewport()
    {
        if (_view == null) return;
        var width = _view.ViewportWidth;
        var height = _view.ViewportHeight;
        if (width < 1 || height < 1 || double.IsNaN(width) || double.IsNaN(height)) return;
        if (Math.Abs(width - _viewport.Width) < 0.5 && Math.Abs(height - _viewport.Height) < 0.5) return;
        _viewport = new Size(width, height);
        InvalidateMeasure();
    }

    void ApplyBars()
    {
        if (_view == null) return;
        var zoomed = _scale > 1.001;
        _view.HorizontalScrollBarVisibility = zoomed ? ScrollBarVisibility.Visible : ScrollBarVisibility.Auto;
        _view.VerticalScrollBarVisibility = zoomed ? ScrollBarVisibility.Visible : ScrollBarVisibility.Auto;
    }

    protected override Size MeasureOverride(Size available)
    {
        var viewW = _viewport.Width > 1 ? _viewport.Width : (double.IsInfinity(available.Width) ? 0 : available.Width);
        var viewH = _viewport.Height > 1 ? _viewport.Height : (double.IsInfinity(available.Height) ? 0 : available.Height);
        if (viewW < 1 || viewH < 1) return new Size(0, 0);
        var fitted = FitSize(viewW, viewH);
        return new Size(Math.Max(1, fitted.Width * _scale), Math.Max(1, fitted.Height * _scale));
    }

    Size FitSize(double viewW, double viewH)
    {
        const double inset = 16;
        var aspect = InkSvg.PageW / InkSvg.PageH;
        if (IsZoom && Zoom is { } region && region.W > 0 && region.H > 0)
            aspect = region.W / region.H;
        var availW = Math.Max(1, viewW - inset * 2);
        var availH = Math.Max(1, viewH - inset * 2);
        var width = availW;
        var height = width / aspect;
        if (height > availH)
        {
            height = availH;
            width = height * aspect;
        }
        return new Size(width, height);
    }

    public void Configure(string background, List<InkStroke> saved, List<InkStroke> remote, List<ActivityQuestion> questions, bool photo, bool dark, string missing)
    {
        _background = background;
        _saved = saved;
        _remote = remote;
        _questions = questions;
        _photo = photo;
        for (var i = 0; i < _photos.Length; i++) _photos[i] = null;
        _dark = dark;
        _missing = missing;
        _paper = null;
        _paperPx = 0;
        _paperKey = "";
        _paperIsRegion = false;
        InvalidateVisual();
    }

    protected override void OnRenderSizeChanged(SizeChangedInfo sizeInfo)
    {
        base.OnRenderSizeChanged(sizeInfo);
        var before = _paperPx;
        EnsurePaper();
        if (_paperPx != before) InvalidateVisual();
    }

    protected override HitTestResult HitTestCore(PointHitTestParameters hitTestParameters)
    {
        var point = hitTestParameters.HitPoint;
        if (point.X < 0 || point.Y < 0 || point.X > ActualWidth || point.Y > ActualHeight) return base.HitTestCore(hitTestParameters);
        return new PointHitTestResult(this, point);
    }

    protected override void OnStylusDown(StylusDownEventArgs e)
    {
        if (e.StylusDevice.TabletDevice.Type != TabletDeviceType.Stylus) return;
        _pen = true;
        CaptureStylus();
        Begin(e.GetPosition(this));
        e.Handled = true;
    }

    protected override void OnStylusMove(StylusEventArgs e)
    {
        if (!_pen || e.InAir) return;
        Drag(e.GetPosition(this));
        e.Handled = true;
    }

    protected override void OnStylusUp(StylusEventArgs e)
    {
        if (!_pen)
        {
            if (IsStylusCaptured) ReleaseStylusCapture();
            return;
        }
        End();
        _pen = false;
        if (IsStylusCaptured) ReleaseStylusCapture();
        e.Handled = true;
    }

    protected override void OnMouseLeftButtonDown(MouseButtonEventArgs e)
    {
        if (_pen) return;
        CaptureMouse();
        Begin(e.GetPosition(this));
        e.Handled = true;
    }

    protected override void OnMouseMove(MouseEventArgs e)
    {
        if (_pen || !IsMouseCaptured || e.LeftButton != MouseButtonState.Pressed) return;
        Drag(e.GetPosition(this));
        e.Handled = true;
    }

    protected override void OnMouseLeftButtonUp(MouseButtonEventArgs e)
    {
        if (_pen) return;
        if (IsMouseCaptured) ReleaseMouseCapture();
        End();
        e.Handled = true;
    }

    void Begin(Point at)
    {
        _downAt = at;
        _last = at;
        _drag = false;
        _stopInk = false;
        if (_photo) return;
        if (Tool == "pan") return;
        var mm = ToMm(at);
        if (!IsZoom && HitRegion(mm) is int index)
        {
            RegionHit?.Invoke(index);
            return;
        }
        if (Tool == "draw")
        {
            if (IsZoom && !InkOk(at)) return;
            _live = new InkStroke();
            Arm(_live);
            _live.Points.Add(mm);
        }
        else if (Tool == "erase")
        {
            _erase.Clear();
            _erase.Add(mm);
        }
        InvalidateVisual();
    }

    void Drag(Point at)
    {
        var drag = new Vector(at.X - _last.X, at.Y - _last.Y);
        _last = at;
        if (Math.Abs(at.X - _downAt.X) + Math.Abs(at.Y - _downAt.Y) > 4) _drag = true;
        if (Tool == "pan")
        {
            if (_view != null)
            {
                _view.ScrollToHorizontalOffset(_view.HorizontalOffset - drag.X);
                _view.ScrollToVerticalOffset(_view.VerticalOffset - drag.Y);
            }
            else
            {
                _pan.X += drag.X;
                _pan.Y += drag.Y;
                InvalidateVisual();
            }
            return;
        }
        if (Tool == "draw" && (_live != null || _stopInk))
        {
            if (IsZoom && !InkOk(at))
            {
                if (_live != null && _live.Points.Count > 0) StrokeFinished?.Invoke(_live);
                _live = null;
                _stopInk = true;
                InvalidateVisual();
                return;
            }
            if (_stopInk) return;
            if (_live == null)
            {
                _live = new InkStroke();
                Arm(_live);
                _live.Points.Add(ToMm(at));
                InvalidateVisual();
                return;
            }
            var mm = ToMm(at);
            var prev = _live.Points[^1];
            var dx = mm.X - prev.X;
            var dy = mm.Y - prev.Y;
            if (dx * dx + dy * dy < InkSvg.MinDist2) return;
            _live.Points.Add(mm);
        }
        else if (Tool == "erase")
        {
            _erase.Add(ToMm(at));
        }
        InvalidateVisual();
    }

    void End()
    {
        if (_sidePhotos && !_drag && HitPhoto(ToMm(_downAt)) is int side && !PhotoFilled(side))
        {
            PhotoHit?.Invoke(side);
            return;
        }
        if (_photo)
        {
            if (!_drag && HitPhoto(ToMm(_downAt)) is int slot && !PhotoFilled(slot))
                PhotoHit?.Invoke(slot);
            return;
        }
        if (Tool == "pan" && !_drag && !IsZoom && HitRegion(ToMm(_downAt)) is int index)
        {
            RegionHit?.Invoke(index);
            return;
        }
        Up();
        _stopInk = false;
    }

    int? HitRegion(InkPoint mm)
    {
        for (var i = 0; i < _questions.Count; i++)
        {
            var region = _questions[i];
            var band = region.PromptH > 0 ? region.PromptH : region.H;
            if (mm.X >= region.X && mm.X <= region.X + region.W && mm.Y >= region.Y && mm.Y <= region.Y + band)
                return i;
        }
        return null;
    }

    void Up()
    {
        if (Tool == "draw" && _live != null && _live.Points.Count > 0)
            StrokeFinished?.Invoke(_live);
        else if (Tool == "erase" && _erase.Count > 0)
            EraseFinished?.Invoke(_erase.ToList());
        _live = null;
        _erase.Clear();
        InvalidateVisual();
    }

    public bool PhotoFilled(int slot) => slot >= 0 && slot < _photos.Length && _photos[slot] != null;

    public void SetPhoto(int slot, ImageSource? image)
    {
        if (slot < 0 || slot >= _photos.Length) return;
        _photos[slot] = image;
        InvalidateVisual();
    }

    (double X, double Y, double W, double H)[] ActiveFrames()
    {
        if (!_sidePhotos) return PhotoFrames();
        const double pageW = 279.4;
        const double pageH = 215.9;
        const double margin = 6;
        var x = pageW / 2 + margin;
        var w = pageW - margin - x;
        var top = margin + 2 * (3 + 1);
        var bottom = pageH - margin;
        const double gap = 4;
        var h = (bottom - top - 2 * gap) / 3;
        var frames = new (double X, double Y, double W, double H)[3];
        for (var i = 0; i < 3; i++)
            frames[i] = (x, top + i * (h + gap), w, h);
        return frames;
    }

    public static ImageSource? EvidenceMark(byte[] bytes)
    {
        string word;
        if (bytes.Length >= 12 && System.Text.Encoding.ASCII.GetString(bytes, 4, 4) == "ftyp") word = "Video";
        else if (bytes.Length >= 4 && bytes[0] == 0x1A && bytes[1] == 0x45 && bytes[2] == 0xDF && bytes[3] == 0xA3) word = "Video";
        else if (bytes.Length >= 7 && System.Text.Encoding.ASCII.GetString(bytes, 0, 7) == "BLENDER") word = "Blender";
        else return null;
        var visual = new DrawingVisual();
        using (var dc = visual.RenderOpen())
        {
            dc.DrawRectangle(Brushes.White, new Pen(Brushes.Gray, 1), new Rect(0, 0, 320, 180));
            dc.DrawText(new FormattedText(word, CultureInfo.CurrentCulture, FlowDirection.LeftToRight, new Typeface("Segoe UI"), 28, Brushes.Black, 1), new Point(24, 70));
        }
        var bmp = new RenderTargetBitmap(320, 180, 96, 96, PixelFormats.Pbgra32);
        bmp.Render(visual);
        bmp.Freeze();
        return bmp;
    }

    static (double X, double Y, double W, double H)[] PhotoFrames()
    {
        const double margin = 10;
        const double gutter = 20;
        const double gap = 4;
        var colW = (InkSvg.PageW - 2 * margin - gutter) / 2;
        const double bodyTop = 18;
        var maxY = InkSvg.PageH - margin;
        var rowH = (maxY - bodyTop - gap * 2) / 3;
        var frames = new (double X, double Y, double W, double H)[6];
        var n = 0;
        foreach (var x in new[] { margin, margin + colW + gutter })
        {
            for (var i = 0; i < 3; i++)
                frames[n++] = (x, bodyTop + i * (rowH + gap), colW, rowH);
        }
        return frames;
    }

    int? HitPhoto(InkPoint mm)
    {
        var frames = ActiveFrames();
        for (var i = 0; i < frames.Length; i++)
        {
            var frame = frames[i];
            if (mm.X >= frame.X && mm.X <= frame.X + frame.W && mm.Y >= frame.Y && mm.Y <= frame.Y + frame.H)
                return i;
        }
        return null;
    }

    void DrawPhotos(DrawingContext dc, Rect page)
    {
        var frames = ActiveFrames();
        const double pad = 1.5;
        for (var i = 0; i < frames.Length; i++)
        {
            var image = i < _photos.Length ? _photos[i] : null;
            if (image == null) continue;
            var box = frames[i];
            var dest = new Rect(
                page.X + (box.X + pad) / InkSvg.PageW * page.Width,
                page.Y + (box.Y + pad) / InkSvg.PageH * page.Height,
                Math.Max(1, (box.W - pad * 2) / InkSvg.PageW * page.Width),
                Math.Max(1, (box.H - pad * 2) / InkSvg.PageH * page.Height));
            dc.DrawImage(image, FitPhoto(dest, image));
        }
    }

    static Rect FitPhoto(Rect box, ImageSource image)
    {
        var sw = image.Width;
        var sh = image.Height;
        if (sw < 1 || sh < 1 || box.Width < 1 || box.Height < 1) return box;
        var scale = Math.Min(box.Width / sw, box.Height / sh);
        var w = sw * scale;
        var h = sh * scale;
        return new Rect(box.X + (box.Width - w) / 2, box.Y + (box.Height - h) / 2, w, h);
    }

    public void UseInk(string color, double width)
    {
        InkColor = string.IsNullOrWhiteSpace(color) ? "#222222" : color;
        InkWidth = width > 0 ? width : InkSvg.StrokeWidthMm;
        if (_live == null) return;
        Arm(_live);
        InvalidateVisual();
    }

    void Arm(InkStroke stroke)
    {
        stroke.Color = InkColor;
        stroke.Width = InkWidth;
        stroke.Theme = _dark ? "dark" : "light";
    }

    bool Inside(Point at) => at.X >= 0 && at.Y >= 0 && at.X <= ActualWidth && at.Y <= ActualHeight;

    bool InkOk(Point at)
    {
        if (!Inside(at)) return false;
        if (!IsZoom || Zoom is not { } region || region.InkW <= 0 || region.InkH <= 0) return true;
        var mm = ToMm(at);
        return mm.X >= region.InkX - 0.05 && mm.X <= region.InkX + region.InkW + 0.05
            && mm.Y >= region.InkY - 0.05 && mm.Y <= region.InkY + region.InkH + 0.05;
    }

    static void DrawLimit(DrawingContext dc, Rect frame)
    {
        var pen = new Pen(Brushes.Black, 1.25)
        {
            DashStyle = new DashStyle([8, 5], 0),
        };
        const double inset = 4;
        dc.DrawRectangle(null, pen, new Rect(
            frame.X + inset,
            frame.Y + inset,
            Math.Max(1, frame.Width - inset * 2),
            Math.Max(1, frame.Height - inset * 2)));
    }

    InkPoint ToMm(Point at)
    {
        var frame = PageRect();
        if (IsZoom && Zoom is { } region && region.W > 0 && region.H > 0)
        {
            return new InkPoint(
                region.X + (at.X - frame.X) / frame.Width * region.W,
                region.Y + (at.Y - frame.Y) / frame.Height * region.H);
        }
        return new InkPoint(
            (at.X - frame.X) / Math.Max(1, frame.Width) * InkSvg.PageW,
            (at.Y - frame.Y) / Math.Max(1, frame.Height) * InkSvg.PageH);
    }

    Rect PageRect() => new(0, 0, Math.Max(1, ActualWidth), Math.Max(1, ActualHeight));

    protected override void OnRender(DrawingContext dc)
    {
        EnsurePaper();
        var frame = PageRect();
        dc.DrawRectangle(Brushes.White, IsZoom ? null : new Pen(Brushes.Gray, 1), frame);
        dc.PushClip(new RectangleGeometry(frame));
        if (_paper != null) dc.DrawImage(_paper, PaperRect(frame));
        else if (_missing.Length > 0)
            dc.DrawText(new FormattedText(_missing + "\nEsta hoja no está en este equipo.", CultureInfo.CurrentCulture, FlowDirection.LeftToRight, new Typeface("Segoe UI"), 16, Brushes.Black, 1), new Point(frame.X + 16, frame.Y + 16));
        if (_photo || _sidePhotos) DrawPhotos(dc, frame);
        foreach (var stroke in _saved.Concat(_remote)) DrawStroke(dc, stroke, frame);
        if (_live != null) DrawStroke(dc, _live, frame);
        dc.Pop();
    }

    Rect PaperRect(Rect frame)
    {
        if (_paperIsRegion) return frame;
        if (IsZoom && Zoom is { } region && region.W > 0 && region.H > 0)
        {
            var scaleX = frame.Width / region.W;
            var scaleY = frame.Height / region.H;
            return new Rect(frame.X - region.X * scaleX, frame.Y - region.Y * scaleY, InkSvg.PageW * scaleX, InkSvg.PageH * scaleY);
        }
        return frame;
    }

    void EnsurePaper()
    {
        if (string.IsNullOrEmpty(_background))
        {
            _paper = null;
            _paperPx = 0;
            _paperKey = "";
            _paperIsRegion = false;
            return;
        }
        if (ActualWidth < 2) return;
        var dpi = VisualTreeHelper.GetDpi(this).DpiScaleX;
        var view = ActualWidth * Math.Max(dpi, 1);
        var need = (int)Math.Ceiling(view);
        var key = PaperKey();
        if (_paper != null && _paperKey == key && (_paperPx >= need || _paperPx >= 4096)) return;
        var target = Math.Clamp(Math.Max(need, (int)Math.Ceiling(view * 2)), 1, 4096);
        ImageSource? next;
        if (IsZoom && Zoom is { } region && region.W > 0 && region.H > 0)
        {
            next = SheetRaster.Region(_background, region.X, region.Y, region.W, region.H, target);
            _paperIsRegion = next != null;
        }
        else
        {
            next = SheetRaster.Paper(_background, target);
            _paperIsRegion = false;
        }
        if (next == null) return;
        _paper = next;
        _paperPx = target;
        _paperKey = key;
    }

    string PaperKey()
    {
        if (IsZoom && Zoom is { } region)
            return _background.GetHashCode() + ":" + region.X + ":" + region.Y + ":" + region.W + ":" + region.H;
        return _background.GetHashCode() + ":page";
    }

    void DrawStroke(DrawingContext dc, InkStroke stroke, Rect frame)
    {
        if (stroke.Points.Count == 0) return;
        var color = (Color)ColorConverter.ConvertFromString(InkSvg.Seen(stroke.Color, stroke.Theme, _dark));
        var mm = stroke.Width > 0 ? stroke.Width : InkSvg.StrokeWidthMm;
        var pen = new Pen(new SolidColorBrush(color), mm * PixelsPerMm(frame))
        {
            StartLineCap = PenLineCap.Round,
            EndLineCap = PenLineCap.Round,
            LineJoin = PenLineJoin.Round,
        };
        if (stroke.Points.Count == 1)
        {
            var p = Place(stroke.Points[0], frame);
            dc.DrawEllipse(pen.Brush, null, p, pen.Thickness / 2, pen.Thickness / 2);
            return;
        }
        var geo = new StreamGeometry();
        using (var ctx = geo.Open())
        {
            var first = Place(stroke.Points[0], frame);
            ctx.BeginFigure(first, false, false);
            var rest = stroke.Points.Skip(1).Select(point => Place(point, frame)).ToList();
            ctx.PolyLineTo(rest, true, true);
        }
        geo.Freeze();
        dc.DrawGeometry(null, pen, geo);
    }

    double PixelsPerMm(Rect frame)
    {
        if (IsZoom && Zoom is { } region && region.W > 0)
            return frame.Width / region.W;
        return frame.Width / InkSvg.PageW;
    }

    Point Place(InkPoint point, Rect frame)
    {
        if (IsZoom && Zoom is { } region && region.W > 0 && region.H > 0)
        {
            return new Point(
                frame.X + (point.X - region.X) / region.W * frame.Width,
                frame.Y + (point.Y - region.Y) / region.H * frame.Height);
        }
        return new Point(frame.X + point.X / InkSvg.PageW * frame.Width, frame.Y + point.Y / InkSvg.PageH * frame.Height);
    }

    public void ZoomWheel(Point at, int delta)
    {
        var oldW = Math.Max(1, ActualWidth);
        var oldH = Math.Max(1, ActualHeight);
        var oldScale = _scale;
        _scale = Math.Clamp(_scale * (delta > 0 ? 1.1 : 0.9), 0.4, 4);
        if (Math.Abs(_scale - oldScale) < 0.0001) return;
        ApplyBars();
        var vx = _view == null ? 0 : at.X - _view.HorizontalOffset;
        var vy = _view == null ? 0 : at.Y - _view.VerticalOffset;
        var fx = at.X / oldW;
        var fy = at.Y / oldH;
        InvalidateMeasure();
        InvalidateVisual();
        if (_view == null) return;
        UpdateLayout();
        _view.ScrollToHorizontalOffset(fx * ActualWidth - vx);
        _view.ScrollToVerticalOffset(fy * ActualHeight - vy);
    }
}
