using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;
using System.Windows.Shell;

namespace Homeschool;

public sealed class MainWindow : Window
{
    readonly AppModel _model;
    readonly Grid _root = new();
    readonly StackPanel _tools = new() { Margin = new Thickness(8, 0, 8, 8) };
    readonly StackPanel _center = new() { Margin = new Thickness(8, 0, 8, 8) };
    string _nav = "";
    TextBlock? _notice;
    bool _refreshing;
    bool _again;
    bool _menusOpen;
    bool _chatOpen;
    Border? _left;
    Border? _right;
    Border? _chat;
    ChatView? _chatView;
    Border? _centerBar;
    Border? _shade;
    Button? _maxButton;
    Button? _menuButton;
    const double MenuWidth = 220;
    const double ToolsWidth = 280;
    const double Edge = 25;
    UIElement? _page;
    IPageTools? _pageTools;

    public MainWindow(AppModel model)
    {
        _model = model;
        Title = "";
        WindowStyle = WindowStyle.None;
        ResizeMode = ResizeMode.CanResize;
        var area = SystemParameters.WorkArea;
        Width = Math.Min(1280, area.Width);
        Height = Math.Min(800, area.Height);
        MinWidth = Math.Min(960, area.Width);
        MinHeight = Math.Min(640, area.Height);
        WindowStartupLocation = WindowStartupLocation.CenterScreen;
        WindowState = WindowState.Maximized;
        FontFamily = new FontFamily("Segoe UI");
        FontSize = 14;
        UseLayoutRounding = true;
        SnapsToDevicePixels = true;
        Stylus.SetIsPressAndHoldEnabled(this, false);
        Stylus.SetIsFlicksEnabled(this, false);
        TextOptions.SetTextFormattingMode(this, TextFormattingMode.Display);
        Content = _root;
        WindowChrome.SetWindowChrome(this, new WindowChrome
        {
            CaptionHeight = 0,
            CornerRadius = new CornerRadius(0),
            GlassFrameThickness = new Thickness(0),
            ResizeBorderThickness = new Thickness(0),
            NonClientFrameEdges = NonClientFrameEdges.None,
            UseAeroCaptionButtons = false,
        });
        SourceInitialized += (_, _) =>
        {
            var source = (HwndSource)PresentationSource.FromVisual(this)!;
            source.AddHook(FitWorkArea);
        };
        StateChanged += (_, _) =>
        {
            var chrome = WindowChrome.GetWindowChrome(this);
            if (chrome == null) return;
            chrome.ResizeBorderThickness = WindowState == WindowState.Maximized ? new Thickness(0) : new Thickness(6);
            SyncMaxGlyph();
        };
        PreviewKeyDown += (_, e) =>
        {
            if (e.Key != Key.Escape) return;
            if (_page is PreparacionView prep && prep.ReleaseSelection())
            {
                e.Handled = true;
                return;
            }
            if (!_menusOpen) return;
            ToggleMenus();
            e.Handled = true;
        };
        PreviewMouseLeftButtonDown += (_, e) =>
        {
            if (!_menusOpen || e.OriginalSource is not DependencyObject source) return;
            if (Inside(_left, source) || Inside(_right, source) || Inside(_chat, source) || Inside(_centerBar, source) || Inside(_menuButton, source)) return;
            ToggleMenus();
            e.Handled = true;
        };
        model.Changed += () => Dispatcher.Invoke(Refresh);
        SizeChanged += (_, _) => LayoutChrome();
        Refresh();
    }

    void Refresh()
    {
        if (_refreshing)
        {
            _again = true;
            return;
        }
        _refreshing = true;
        try
        {
            do
            {
                _again = false;
                try { Paint(); }
                catch (Exception ex) { ActionLog.Crash(ex); }
            }
            while (_again);
        }
        finally
        {
            _refreshing = false;
        }
    }

    void Paint()
    {
        Background = _model.Dark ? Brushes.Black : new SolidColorBrush(Color.FromRgb(244, 241, 234));
        Foreground = _model.Dark ? Brushes.White : new SolidColorBrush(Color.FromRgb(27, 25, 22));
        var editor = _model.Editor;
        var key = _model.SignedIn
            ? "in|" + _model.Current + "|" + (editor == null ? "" : editor.Student + "|" + editor.Day + "|" + editor.Section)
            : "out";
        var note = _model.Notice.Replace('\n', ' ');
        if (note.Length > 120) note = note[..120];
        ActionLog.Write("ui", "paint " + key + " " + (note.Length == 0 ? "-" : note));
        if (_notice != null) _notice.Text = _model.Notice;
        if (key == _nav && _root.Children.Count > 0)
        {
            PullLives(_root);
            return;
        }
        _nav = key;
        _root.Children.Clear();
        _root.Children.Add(Frame(_model.SignedIn ? Shell() : Login(), _model.SignedIn));
    }

    UIElement Frame(UIElement page, bool tools)
    {
        _page = page;
        _pageTools = page is DependencyObject node ? FindTools(node) : null;
        var dynamicMenu = DynamicMenu(tools);
        if (_pageTools is { } pageTools)
            pageTools.ToolsChanged += () =>
            {
                if (!_menusOpen) return;
                if (pageTools.HasDynamicMenu) pageTools.FillTools(_tools);
                pageTools.FillCenter(_center);
                ShowCenter(_center.Children.Count > 0);
            };
        if (_tools.Parent is ContentControl parent) parent.Content = null;
        if (_center.Parent is ContentControl centerParent) centerParent.Content = null;
        var host = new Grid();
        host.Children.Add(page);
        var menu = new DockPanel();
        var windowRow = new StackPanel
        {
            Orientation = Orientation.Horizontal,
            HorizontalAlignment = HorizontalAlignment.Center,
            Margin = new Thickness(0, 8, 0, 4),
        };
        windowRow.Children.Add(MoveButton());
        windowRow.Children.Add(WindowButton("\uE921", "Minimizar", () => WindowState = WindowState.Minimized));
        _maxButton = WindowButton("\uE922", "Maximizar", ToggleMax);
        windowRow.Children.Add(_maxButton);
        windowRow.Children.Add(WindowButton("\uE8BB", "Cerrar menú", ToggleMenus));
        SyncMaxGlyph();
        DockPanel.SetDock(windowRow, Dock.Top);
        menu.Children.Add(windowRow);
        var salir = Chrome.Word("Salir", Close, plain: true);
        salir.Background = new SolidColorBrush(Color.FromRgb(176, 32, 32));
        salir.Foreground = Brushes.White;
        salir.HorizontalAlignment = HorizontalAlignment.Stretch;
        salir.HorizontalContentAlignment = HorizontalAlignment.Center;
        salir.Margin = new Thickness(12, 8, 12, 12);
        salir.MinHeight = 40;
        DockPanel.SetDock(salir, Dock.Bottom);
        menu.Children.Add(salir);
        var leftBody = new StackPanel { Margin = new Thickness(12, 4, 12, 12) };
        if (tools)
        {
            leftBody.Children.Add(new TextBlock
            {
                Text = _model.SessionLabel,
                FontSize = 16,
                Margin = new Thickness(0, 8, 0, 8),
                TextWrapping = TextWrapping.Wrap,
                Foreground = Brushes.Black,
            });
            foreach (Dest dest in Enum.GetValues<Dest>())
            {
                if (!DestRules.Allowed(dest, _model.Role)) continue;
                var item = dest;
                leftBody.Children.Add(Chrome.Nav(DestRules.Glyph(item), DestRules.Label(item), () =>
                {
                    if (item == Dest.Chat)
                    {
                        _chatOpen = !_chatOpen;
                        LayoutChrome();
                        return;
                    }
                    _model.GoDest(item);
                }, on: item == Dest.Chat ? _chatOpen : _model.Current == item));
            }
            leftBody.Children.Add(Chrome.Word(_model.Dark ? "Tema claro" : "Tema oscuro", _model.ToggleTheme, plain: true));
            leftBody.Children.Add(Chrome.Word("Subir", _model.Upload, plain: true));
            leftBody.Children.Add(Chrome.Word("Enviar logs", _model.SendLogs, plain: true));
        }
        menu.Children.Add(new ScrollViewer
        {
            Content = leftBody,
            VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
            HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
        });
        _left = new Border
        {
            Width = MenuWidth,
            HorizontalAlignment = HorizontalAlignment.Right,
            Margin = new Thickness(0, Edge, dynamicMenu ? ToolsWidth + Edge : Edge, Edge),
            Background = Brushes.White,
            BorderBrush = Brushes.Gray,
            BorderThickness = new Thickness(1, 0, 0, 0),
            Visibility = _menusOpen ? Visibility.Visible : Visibility.Collapsed,
            Child = menu,
        };
        Panel.SetZIndex(_left, 8);
        _tools.Children.Clear();
        _right = new Border
        {
            Width = ToolsWidth,
            HorizontalAlignment = HorizontalAlignment.Right,
            Margin = new Thickness(0, Edge, Edge, Edge),
            Background = Brushes.White,
            BorderBrush = Brushes.Gray,
            BorderThickness = new Thickness(1, 0, 0, 0),
            Visibility = _menusOpen && dynamicMenu ? Visibility.Visible : Visibility.Collapsed,
            Child = new ScrollViewer { Content = _tools, VerticalScrollBarVisibility = ScrollBarVisibility.Auto },
        };
        Panel.SetZIndex(_right, 8);
        var chatBody = EnsureChat();
        if (chatBody.Parent is Decorator previous) previous.Child = null;
        _chat = new Border
        {
            HorizontalAlignment = HorizontalAlignment.Right,
            Margin = new Thickness(0, Edge, Edge, Edge),
            Background = Brushes.White,
            BorderBrush = Brushes.Gray,
            BorderThickness = new Thickness(1, 0, 0, 0),
            Visibility = Visibility.Collapsed,
            Child = chatBody,
        };
        Panel.SetZIndex(_chat, 8);
        _centerBar = new Border
        {
            Width = 280,
            HorizontalAlignment = HorizontalAlignment.Center,
            Margin = new Thickness(0, Edge, 0, Edge),
            Background = Brushes.White,
            BorderBrush = Brushes.Gray,
            BorderThickness = new Thickness(1, 0, 1, 0),
            Visibility = Visibility.Collapsed,
            Child = new ScrollViewer { Content = _center, VerticalScrollBarVisibility = ScrollBarVisibility.Auto },
        };
        Panel.SetZIndex(_centerBar, 8);
        _tools.Children.Clear();
        _center.Children.Clear();
        if (_menusOpen && dynamicMenu && _pageTools != null)
        {
            _pageTools.FillTools(_tools);
            _pageTools.FillCenter(_center);
            ShowCenter(_center.Children.Count > 0);
        }
        else if (_menusOpen && tools && _pageTools != null)
        {
            _pageTools.FillCenter(_center);
            ShowCenter(_center.Children.Count > 0);
        }
        else if (_menusOpen && dynamicMenu) _tools.Children.Add(new TextBlock { Text = "Esta página no tiene herramientas.", TextWrapping = TextWrapping.Wrap, Margin = new Thickness(8) });
        _shade = new Border
        {
            Background = Brushes.Transparent,
            Visibility = _menusOpen ? Visibility.Visible : Visibility.Collapsed,
        };
        _shade.MouseLeftButtonDown += (_, e) => CloseFromOutside(e);
        _shade.StylusDown += (_, e) => CloseFromOutside(e);
        Panel.SetZIndex(_shade, 7);
        var opener = MenuButton();
        _menuButton = opener;
        host.Children.Add(_shade);
        host.Children.Add(_left);
        host.Children.Add(_centerBar);
        host.Children.Add(_right);
        host.Children.Add(_chat);
        host.Children.Add(opener);
        LayoutChrome();
        return host;
    }

    ChatView EnsureChat()
    {
        _chatView ??= new ChatView(_model, () =>
        {
            _chatOpen = false;
            LayoutChrome();
        });
        return _chatView;
    }

    void LayoutChrome()
    {
        var signed = _model.SignedIn;
        var dynamicMenu = DynamicMenu(signed);
        var chatWidth = 0d;
        if (_chatOpen && signed && ActualWidth > MenuWidth)
            chatWidth = Math.Max(240, (ActualWidth - MenuWidth) / 2);
        if (_chat != null)
        {
            _chat.Width = chatWidth;
            _chat.Margin = new Thickness(0, Edge, Edge, Edge);
            _chat.Visibility = _menusOpen && _chatOpen && signed ? Visibility.Visible : Visibility.Collapsed;
        }
        if (_right != null)
        {
            _right.Margin = new Thickness(0, Edge, Edge, Edge);
            _right.Visibility = _menusOpen && dynamicMenu && !_chatOpen ? Visibility.Visible : Visibility.Collapsed;
        }
        if (_left != null)
        {
            var reserve = 0d;
            if (_menusOpen && signed) reserve = _chatOpen ? chatWidth : dynamicMenu ? ToolsWidth : 0;
            _left.Margin = new Thickness(0, Edge, reserve > 0 ? reserve + Edge : Edge, Edge);
            _left.Visibility = _menusOpen ? Visibility.Visible : Visibility.Collapsed;
        }
        if (_centerBar != null)
            _centerBar.Margin = new Thickness(0, Edge, 0, Edge);
        if (_menuButton != null)
            _menuButton.Visibility = _menusOpen ? Visibility.Collapsed : Visibility.Visible;
        if (_shade != null)
            _shade.Visibility = _menusOpen ? Visibility.Visible : Visibility.Collapsed;
    }

    void ToggleMenus()
    {
        _menusOpen = !_menusOpen;
        var signed = _model.SignedIn;
        if (!_menusOpen || !signed)
        {
            ShowCenter(false);
            LayoutChrome();
            return;
        }
        _tools.Children.Clear();
        _center.Children.Clear();
        if (_pageTools != null)
        {
            if (_pageTools.HasDynamicMenu) _pageTools.FillTools(_tools);
            _pageTools.FillCenter(_center);
            ShowCenter(_center.Children.Count > 0);
        }
        else if (DynamicMenu(signed))
        {
            _tools.Children.Add(new TextBlock { Text = "Esta página no tiene herramientas.", TextWrapping = TextWrapping.Wrap, Margin = new Thickness(8) });
            ShowCenter(false);
        }
        LayoutChrome();
    }

    bool DynamicMenu(bool signed) => signed && _pageTools is not { HasDynamicMenu: false };

    void ShowCenter(bool open)
    {
        if (_centerBar != null) _centerBar.Visibility = open ? Visibility.Visible : Visibility.Collapsed;
    }

    Button MenuButton()
    {
        var bars = new StackPanel { Width = 18, HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center };
        for (var i = 0; i < 3; i++)
        {
            bars.Children.Add(new Border
            {
                Height = 4.5,
                Background = Brushes.Black,
                Margin = new Thickness(0, 0, 0, i == 2 ? 0 : 4.5),
            });
        }
        var button = new Button
        {
            Content = bars,
            Width = 40,
            Height = 40,
            Background = Brushes.White,
            BorderBrush = Brushes.Black,
            BorderThickness = new Thickness(2),
            Template = Chrome.Bare,
            HorizontalAlignment = HorizontalAlignment.Right,
            VerticalAlignment = VerticalAlignment.Top,
            Margin = new Thickness(0, Edge, Edge, 0),
            ToolTip = "Menú",
            Visibility = _menusOpen ? Visibility.Collapsed : Visibility.Visible,
        };
        button.Click += (_, _) => ToggleMenus();
        Panel.SetZIndex(button, 30);
        return button;
    }

    static IPageTools? FindTools(DependencyObject node)
    {
        if (node is IPageTools tools) return tools;
        foreach (var child in LogicalTreeHelper.GetChildren(node))
        {
            if (child is not DependencyObject next) continue;
            var found = FindTools(next);
            if (found != null) return found;
        }
        return null;
    }

    static bool Inside(DependencyObject? root, DependencyObject? node)
    {
        while (node != null)
        {
            if (ReferenceEquals(node, root)) return true;
            node = node is Visual ? VisualTreeHelper.GetParent(node) : LogicalTreeHelper.GetParent(node);
        }
        return false;
    }

    void CloseFromOutside(InputEventArgs e)
    {
        if (!_menusOpen) return;
        ToggleMenus();
        e.Handled = true;
    }

    Button WindowButton(string glyph, string tip, Action click)
    {
        var button = Chrome.Icon(glyph, tip, click);
        button.Margin = new Thickness(4, 0, 4, 0);
        return button;
    }

    Button MoveButton()
    {
        var button = WindowButton("\uE7C2", "Arrastra para mover", () => { });
        button.PreviewMouseLeftButtonDown += (_, e) =>
        {
            if (e.ClickCount == 2)
            {
                ToggleMax();
                e.Handled = true;
                return;
            }
            try { DragMove(); }
            catch (InvalidOperationException) { }
            e.Handled = true;
        };
        return button;
    }

    void SyncMaxGlyph()
    {
        if (_maxButton == null) return;
        var maxed = WindowState == WindowState.Maximized;
        _maxButton.Content = maxed ? "\uE923" : "\uE922";
        _maxButton.ToolTip = maxed ? "Restaurar" : "Maximizar";
    }

    void ToggleMax() => WindowState = WindowState == WindowState.Maximized ? WindowState.Normal : WindowState.Maximized;

    UIElement Login()
    {
        var email = Chrome.Box("Correo");
        var password = Chrome.Secret();
        var notice = Chrome.Note(_model.Notice);
        notice.Foreground = (Brush)Application.Current.FindResource("Brush.Off");
        _notice = notice;
        void Enter() => _model.Login(email.Text, password.Password);
        email.KeyDown += (_, e) =>
        {
            if (e.Key != Key.Enter) return;
            password.Focus();
            e.Handled = true;
        };
        password.KeyDown += (_, e) =>
        {
            if (e.Key != Key.Enter) return;
            Enter();
            e.Handled = true;
        };
        var form = new StackPanel();
        form.Children.Add(new TextBlock { Text = "Homeschool", FontSize = 28, FontWeight = FontWeights.SemiBold });
        form.Children.Add(new TextBlock
        {
            Text = "Entra con tu cuenta",
            Margin = new Thickness(0, 4, 0, 20),
            Opacity = 0.7,
        });
        form.Children.Add(new TextBlock { Text = "Correo" });
        form.Children.Add(email);
        form.Children.Add(new TextBlock { Text = "Contraseña", Margin = new Thickness(0, 16, 0, 0) });
        form.Children.Add(password);
        form.Children.Add(Chrome.Primary("Entrar", Enter));
        form.Children.Add(notice);
        return new Border
        {
            Width = 400,
            Padding = new Thickness(28),
            Background = Brushes.White,
            BorderBrush = (Brush)Application.Current.FindResource("Brush.Line"),
            BorderThickness = new Thickness(1),
            CornerRadius = new CornerRadius(8),
            HorizontalAlignment = HorizontalAlignment.Center,
            VerticalAlignment = VerticalAlignment.Center,
            Child = form,
        };
    }

    UIElement Shell()
    {
        var host = new Grid();
        host.Children.Add(Page());
        if (_model.Current == Dest.Clases)
        {
            _notice = null;
            return host;
        }
        var notice = Chrome.Note(_model.Notice);
        _notice = notice;
        notice.HorizontalAlignment = HorizontalAlignment.Center;
        notice.VerticalAlignment = VerticalAlignment.Top;
        notice.Margin = new Thickness(16, 16, 70, 0);
        Panel.SetZIndex(notice, 3);
        host.Children.Add(notice);
        return host;
    }

    UIElement Page()
    {
        if (_model.Current == Dest.Clases && _model.Editor != null)
            return new EditorView(_model, _model.Editor);
        return _model.Current switch
        {
            Dest.Clases => new ClasesView(_model),
            Dest.Chat => new ChatView(_model),
            Dest.Salidas => new SalidasView(_model),
            Dest.Proyectos => new ProyectosView(_model),
            Dest.Portafolios => new PortafoliosView(_model),
            Dest.Progresos => new ProgresosView(_model),
            Dest.Programa => new ProgramaView(_model),
            Dest.Perfil => new PerfilView(_model),
            Dest.Estudiantes => new EstudiantesView(_model),
            Dest.Tutores => new TutoresView(_model),
            Dest.Usuarios => new UsuariosView(_model),
            Dest.Claves => new ClavesView(_model),
            Dest.Agentes => new AgentesView(_model),
            Dest.Preparacion => new PreparacionView(_model),
            _ => new ClasesView(_model),
        };
    }

    public void ShowMenu() => ToggleMenus();

    IntPtr FitWorkArea(IntPtr hwnd, int msg, IntPtr wParam, IntPtr lParam, ref bool handled)
    {
        const int wmGetMinMaxInfo = 0x0024;
        if (msg != wmGetMinMaxInfo) return IntPtr.Zero;
        var monitor = MonitorFromWindow(hwnd, 2);
        var info = new MonitorInfo { cbSize = Marshal.SizeOf<MonitorInfo>() };
        if (monitor == IntPtr.Zero || !GetMonitorInfo(monitor, ref info)) return IntPtr.Zero;
        var limits = Marshal.PtrToStructure<MinMaxInfo>(lParam);
        var work = info.rcWork;
        var screen = info.rcMonitor;
        limits.ptMaxPosition.x = work.Left - screen.Left;
        limits.ptMaxPosition.y = work.Top - screen.Top;
        limits.ptMaxSize.x = work.Right - work.Left;
        limits.ptMaxSize.y = work.Bottom - work.Top;
        Marshal.StructureToPtr(limits, lParam, true);
        handled = true;
        return IntPtr.Zero;
    }

    [DllImport("user32.dll")]
    static extern IntPtr MonitorFromWindow(IntPtr hwnd, uint flags);

    [DllImport("user32.dll", CharSet = CharSet.Auto)]
    static extern bool GetMonitorInfo(IntPtr monitor, ref MonitorInfo info);

    public void CloseMenus()
    {
        if (_menusOpen) ToggleMenus();
    }

    static void PullLives(DependencyObject root)
    {
        foreach (var child in LogicalTreeHelper.GetChildren(root))
        {
            if (child is not DependencyObject node) continue;
            if (node is ILiveView live) live.Pull();
        PullLives(node);
    }
}

[StructLayout(LayoutKind.Sequential)]
struct DeskPoint
{
    public int x;
    public int y;
}

[StructLayout(LayoutKind.Sequential)]
struct MinMaxInfo
{
    public DeskPoint ptReserved;
    public DeskPoint ptMaxSize;
    public DeskPoint ptMaxPosition;
    public DeskPoint ptMinTrackSize;
    public DeskPoint ptMaxTrackSize;
}

[StructLayout(LayoutKind.Sequential)]
struct DeskRect
{
    public int Left;
    public int Top;
    public int Right;
    public int Bottom;
}

[StructLayout(LayoutKind.Sequential, CharSet = CharSet.Auto)]
struct MonitorInfo
{
    public int cbSize;
    public DeskRect rcMonitor;
    public DeskRect rcWork;
    public int dwFlags;
}
}
