using System.Globalization;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Documents;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Threading;
using Microsoft.Win32;

namespace Homeschool;

public sealed class EditorView : Grid, ILiveView
{
    readonly AppModel _model;
    readonly ClassTarget _target;
    readonly SheetSurface _sheet = new();
    readonly StackPanel _rail = Chrome.Bar();
    readonly ColumnDefinition _railColumn = new() { Width = new GridLength(Chrome.Rail) };
    readonly Grid _stage = new();
    readonly TextBlock _sync = new() { FontFamily = new FontFamily("Segoe MDL2 Assets"), FontSize = 16, HorizontalAlignment = HorizontalAlignment.Center };
    readonly TextBlock _syncCount = new() { FontSize = 11, HorizontalAlignment = HorizontalAlignment.Right };
    readonly TextBlock _balance = new() { FontSize = 11, TextWrapping = TextWrapping.Wrap, Width = 48, TextAlignment = TextAlignment.Center };
    readonly Border _zoom = new() { Margin = new Thickness(16), Background = Brushes.White, Visibility = Visibility.Collapsed };
    readonly Border _board = new() { Background = Brushes.White, Visibility = Visibility.Collapsed };
    readonly Border _compare = new() { Margin = new Thickness(16), Background = Brushes.White, Visibility = Visibility.Collapsed };
    readonly Border _review = new() { HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center, Background = Brushes.White, Padding = new Thickness(16), Visibility = Visibility.Collapsed };
    int _page = 1;
    string _tool = "pan";
    string _brush = "Grafito";
    Button? _colorButton;
    string _color = "#222222";
    double _strokeMm = 0.125;
    bool _expanded;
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
        ColumnDefinitions.Add(_railColumn);
        ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
        var scroller = new ScrollViewer
        {
            Content = _rail,
            VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
            HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
        };
        Children.Add(scroller);
        _stage.ClipToBounds = true;
        _stage.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        _stage.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
        var widths = StrokeWidthBar();
        Grid.SetRow(widths, 0);
        Panel.SetZIndex(widths, 6);
        _stage.Children.Add(widths);
        var sheetView = SheetSurface.WithBars(_sheet);
        Grid.SetRow(sheetView, 1);
        _stage.Children.Add(sheetView);
        _stage.Children.Add(_zoom);
        _stage.Children.Add(_board);
        _stage.Children.Add(_compare);
        _stage.Children.Add(_review);
        Grid.SetColumn(_stage, 1);
        Grid.SetRow(_zoom, 1);
        Grid.SetRow(_board, 1);
        Grid.SetRow(_compare, 1);
        Grid.SetRow(_review, 1);
        Panel.SetZIndex(sheetView, 0);
        Panel.SetZIndex(_zoom, 2);
        Panel.SetZIndex(_board, 3);
        Panel.SetZIndex(_compare, 3);
        Panel.SetZIndex(_review, 4);
        Children.Add(_stage);
        BuildRail();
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
        };
        slider.ValueChanged += (_, e) =>
        {
            _strokeMm = Math.Round(e.NewValue, 2);
            label.Text = MmLabel(_strokeMm) + " mm";
        };
        var row = new Grid { Margin = new Thickness(0, 4, 8, 4) };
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

    void BuildRail()
    {
        Release(_sync);
        Release(_syncCount);
        Release(_balance);
        _rail.Children.Clear();
        _rail.Children.Add(Chrome.Icon("\uE700", "Menú", () =>
        {
            if (Window.GetWindow(this) is MainWindow window) window.ShowMenu();
        }));
        _rail.Children.Add(Chrome.Icon("\uE740", "Pantalla completa", () =>
        {
            _expanded = !_expanded;
            _railColumn.Width = _expanded ? new GridLength(0) : new GridLength(Chrome.Rail);
            _sheet.Expanded = _expanded;
            _sheet.Fit();
            BuildRail();
        }, _expanded));
        _rail.Children.Add(Chrome.Icon("\uE7C0", "Mover", () => SetTool("pan"), _tool == "pan"));
        _rail.Children.Add(Chrome.Icon("\uE749", "Imprimir", PrintWords));
        _rail.Children.Add(Chrome.Icon("\uE9D5", "Criterios generales", () => CriteriaWindow("global")));
        _rail.Children.Add(Chrome.Icon("\uE898", "Guardar en el servidor", () => _ = SaveAllAsync(merge: true)));
        _rail.Children.Add(Chrome.Icon("\uE896", "Bajar del servidor", () => _ = PullServerAsync()));
        var sync = new Button { ToolTip = "Progreso de guardado", Width = 64, MinHeight = 48, Margin = new Thickness(0, 4, 0, 0), HorizontalAlignment = HorizontalAlignment.Center };
        var syncStack = new StackPanel();
        syncStack.Children.Add(_sync);
        syncStack.Children.Add(_syncCount);
        sync.Content = syncStack;
        sync.Click += (_, _) => ShowProgress();
        _rail.Children.Add(sync);
        _rail.Children.Add(Chrome.Icon("\uE76D", "Lápiz", () =>
        {
            if (_zoomAt >= 0) SetTool("draw");
            else if (_questions.Count > 0) OpenZoom(0);
            else SetTool("draw");
        }, _tool == "draw"));
        _rail.Children.Add(Chrome.Icon("\uE99A", "Criterios de esta clase", () => CriteriaWindow("class")));
        _rail.Children.Add(Chrome.Icon("\uE8C7", "Clases", () =>
        {
            _board.Visibility = _board.Visibility == Visibility.Visible ? Visibility.Collapsed : Visibility.Visible;
            if (_board.Visibility == Visibility.Visible) _board.Child = new ClasesView(_model);
        }));
        _rail.Children.Add(Chrome.Icon("\uE8F1", "Comparación", () => _model.OpenClassCompare(_target.Day, _target.Section)));
        foreach (var index in SheetFiles.Indexes(_model.Store, _target.Student, _target.Day, _target.Section))
        {
            var page = index;
            var mark = Chrome.Word("H" + page, () => ChangeSheet(page));
            mark.HorizontalAlignment = HorizontalAlignment.Center;
            mark.MaxWidth = 64;
            _rail.Children.Add(mark);
        }
        var review = Chrome.Word("revisar", () => _ = ReviewClassAsync());
        review.HorizontalAlignment = HorizontalAlignment.Center;
        review.MaxWidth = 64;
        review.Background = new SolidColorBrush(Color.FromRgb(31, 122, 77));
        review.Foreground = Brushes.White;
        _rail.Children.Add(review);
        if (_model.Role == "admin") _rail.Children.Add(_balance);
        PaintSync();
    }

    void SetTool(string tool)
    {
        _tool = tool;
        _sheet.Tool = tool;
        BuildRail();
    }

    void ChangeSheet(int index)
    {
        _room?.Close();
        _zoomAt = -1;
        _zoom.Visibility = Visibility.Collapsed;
        _page = index;
        _sheet.Fit();
        LoadSheet();
        BuildRail();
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
        _room?.Close();
        var target = _target with { Sheet = _page };
        _room = _model.JoinInk(target, OnRoom, () => Dispatcher.Invoke(() => _ = SaveAllAsync(merge: true)));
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

    void ShowZoom()
    {
        var region = _questions[_zoomAt];
        var stack = new Grid();
        stack.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
        stack.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
        var bar = new StackPanel { Orientation = Orientation.Horizontal };
        var dots = new StackPanel { Orientation = Orientation.Horizontal };
        for (var i = 0; i < _questions.Count; i++)
        {
            var at = i;
            var chosen = at == _zoomAt;
            var dot = new Button
            {
                Width = 16,
                Height = 16,
                Margin = new Thickness(4, 0, 0, 0),
                ToolTip = "Pregunta " + (at + 1),
                Background = Brushes.Transparent,
                BorderBrush = chosen ? Brushes.Black : Brushes.Gray,
                BorderThickness = new Thickness(chosen ? 3 : 1),
                Template = Chrome.Bare,
            };
            dot.Click += (_, _) => OpenZoom(at);
            dots.Children.Add(dot);
        }
        bar.Children.Add(new ScrollViewer { Content = dots, HorizontalScrollBarVisibility = ScrollBarVisibility.Auto, VerticalScrollBarVisibility = ScrollBarVisibility.Disabled, Width = 280 });
        foreach (var name in new[] { "Grafito", "Aspersor", "Pincel", "Pluma" })
        {
            var brush = name;
            bar.Children.Add(Chrome.Word(brush, () => { _brush = brush; ShowZoom(); }, on: _brush == brush, plain: true));
        }
        bar.Children.Add(Chrome.Icon("\uE76D", "Lápiz", () => { SetTool("draw"); ShowZoom(); }, _tool == "draw"));
        _colorButton = Chrome.Icon("\uE8D4", "Color", CycleColor, true, InkColor());
        bar.Children.Add(_colorButton);
        bar.Children.Add(Chrome.Icon("\uE75C", "Goma", () => { SetTool("erase"); ShowZoom(); }, _tool == "erase", _tool == "erase" ? Brushes.Firebrick : null));
        bar.Children.Add(Chrome.Icon("\uE7A7", "Deshacer", Undo));
        bar.Children.Add(Chrome.Word("Revisar", () => _ = ReviewRegionAsync()));
        bar.Children.Add(Chrome.Icon("\uE711", "Cerrar", CloseZoom));
        Grid.SetRow(bar, 0);
        stack.Children.Add(bar);
        var surface = new SheetSurface { Tool = _tool, IsZoom = true, Zoom = region };
        surface.Configure(SheetFiles.Background(_model.Store, _target.Student, _target.Day, _target.Section, _page), _saved, _remote, _questions, false, _model.Dark, "");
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
        _zoom.Child = stack;
        _zoom.HorizontalAlignment = HorizontalAlignment.Stretch;
        _zoom.VerticalAlignment = VerticalAlignment.Stretch;
        _zoom.Visibility = Visibility.Visible;
        _zoom.BorderBrush = new SolidColorBrush(Color.FromRgb(200, 194, 180));
        _zoom.BorderThickness = new Thickness(1);
        _sheet.IsHitTestVisible = false;
        Panel.SetZIndex(_zoom, 2);
    }

    void CloseZoom()
    {
        _zoomAt = -1;
        _colorButton = null;
        _zoom.Visibility = Visibility.Collapsed;
        _zoom.Child = null;
        _sheet.IsHitTestVisible = true;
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
        if (_colorButton == null) return;
        var ink = InkColor();
        _colorButton.Foreground = ink;
        _colorButton.BorderBrush = ink;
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

    void AskPhoto()
    {
        var dialog = new Window
        {
            Title = "Cargar imagen",
            Width = 360,
            Height = 180,
            Owner = Window.GetWindow(this),
            WindowStartupLocation = WindowStartupLocation.CenterOwner,
        };
        var stack = new StackPanel { Margin = new Thickness(16) };
        stack.Children.Add(Chrome.Word("Cargar del dispositivo", () =>
        {
            var pick = new OpenFileDialog { Filter = "Imágenes|*.png;*.jpg;*.jpeg;*.webp" };
            if (pick.ShowDialog() == true)
                _model.QueuePhoto(File.ReadAllBytes(pick.FileName), _target.Student, _target.Day, _target.Section);
            dialog.Close();
        }));
        stack.Children.Add(Chrome.Word("Tomar foto", async () =>
        {
            try
            {
                var bytes = await CameraGrab.TakeJpegAsync();
                if (bytes != null)
                    _model.QueuePhoto(bytes, _target.Student, _target.Day, _target.Section);
                else _model.Notice = "No se pudo usar la cámara.";
            }
            catch
            {
                _model.Notice = "No se pudo usar la cámara.";
                _model.Touch();
            }
            dialog.Close();
        }));
        stack.Children.Add(Chrome.Word("Cerrar", dialog.Close));
        dialog.Content = stack;
        dialog.ShowDialog();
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
        var stack = new DockPanel();
        DockPanel.SetDock(line, Dock.Top);
        stack.Children.Add(line);
        stack.Children.Add(new ScrollViewer { Content = places, HorizontalScrollBarVisibility = ScrollBarVisibility.Auto, VerticalScrollBarVisibility = ScrollBarVisibility.Disabled });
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
    public bool Expanded { get; set; }
    public bool IsZoom { get; set; }
    public ActivityQuestion? Zoom { get; set; }
    public event Action<InkStroke>? StrokeFinished;
    public event Action<List<InkPoint>>? EraseFinished;
    public event Action<int>? RegionHit;
    public event Action? PhotoHit;

    string _background = "";
    ImageSource? _paper;
    int _paperPx;
    string _paperKey = "";
    bool _paperIsRegion;
    List<InkStroke> _saved = new();
    List<InkStroke> _remote = new();
    List<ActivityQuestion> _questions = new();
    bool _photo;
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
        if (!_pen) return;
        End();
        _pen = false;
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
        if (_photo)
        {
            if (Tool != "pan") PhotoHit?.Invoke();
            return;
        }
        if (Tool == "pan") return;
        var mm = ToMm(at);
        if (!IsZoom && HitRegion(mm) is int index)
        {
            RegionHit?.Invoke(index);
            return;
        }
        if (Tool == "draw")
        {
            if (IsZoom && !Inside(at)) return;
            _live = new InkStroke();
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
            if (IsZoom && !Inside(at))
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
        if (_photo && Tool == "pan" && !_drag)
        {
            PhotoHit?.Invoke();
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

    bool Inside(Point at) => at.X >= 0 && at.Y >= 0 && at.X <= ActualWidth && at.Y <= ActualHeight;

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
        dc.DrawRectangle(Brushes.White, new Pen(Brushes.Gray, 1), frame);
        dc.PushClip(new RectangleGeometry(frame));
        if (_paper != null) dc.DrawImage(_paper, PaperRect(frame));
        else if (_missing.Length > 0)
            dc.DrawText(new FormattedText(_missing + "\nEsta hoja no está en este equipo.", CultureInfo.CurrentCulture, FlowDirection.LeftToRight, new Typeface("Segoe UI"), 16, Brushes.Black, 1), new Point(frame.X + 16, frame.Y + 16));
        foreach (var stroke in _saved.Concat(_remote)) DrawStroke(dc, stroke, frame);
        if (_live != null) DrawStroke(dc, _live, frame);
        if (IsZoom) DrawLimit(dc, frame);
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
