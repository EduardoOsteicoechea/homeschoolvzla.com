using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Media;

namespace Homeschool;

public sealed class MainWindow : Window
{
    readonly AppModel _model;
    readonly Grid _root = new();
    string _nav = "";
    TextBlock? _notice;
    bool _refreshing;
    bool _again;

    public MainWindow(AppModel model)
    {
        _model = model;
        Title = "";
        var area = SystemParameters.WorkArea;
        Width = Math.Min(1280, area.Width);
        Height = Math.Min(800, area.Height);
        MaxWidth = area.Width;
        MaxHeight = area.Height;
        MinWidth = Math.Min(960, area.Width);
        MinHeight = Math.Min(640, area.Height);
        WindowStartupLocation = WindowStartupLocation.CenterScreen;
        FontFamily = new FontFamily("Segoe UI");
        FontSize = 14;
        UseLayoutRounding = true;
        SnapsToDevicePixels = true;
        TextOptions.SetTextFormattingMode(this, TextFormattingMode.Display);
        Content = _root;
        SourceInitialized += (_, _) => HideCaptionMark();
        model.Changed += () => Dispatcher.Invoke(Refresh);
        Refresh();
    }

    void HideCaptionMark()
    {
        var hwnd = new WindowInteropHelper(this).Handle;
        const int extra = -20;
        const int dialogFrame = 0x0001;
        var style = GetWindowLongPtr(hwnd, extra);
        SetWindowLongPtr(hwnd, extra, new IntPtr(style.ToInt64() | dialogFrame));
        SendMessage(hwnd, 0x0080, IntPtr.Zero, IntPtr.Zero);
        SendMessage(hwnd, 0x0080, new IntPtr(1), IntPtr.Zero);
        SetWindowPos(hwnd, IntPtr.Zero, 0, 0, 0, 0, 0x0001 | 0x0002 | 0x0004 | 0x0020);
    }

    [DllImport("user32.dll", EntryPoint = "GetWindowLongPtrW")]
    static extern IntPtr GetWindowLongPtr(IntPtr hwnd, int index);

    [DllImport("user32.dll", EntryPoint = "SetWindowLongPtrW")]
    static extern IntPtr SetWindowLongPtr(IntPtr hwnd, int index, IntPtr value);

    [DllImport("user32.dll")]
    static extern bool SetWindowPos(IntPtr hwnd, IntPtr after, int x, int y, int width, int height, uint flags);

    [DllImport("user32.dll")]
    static extern IntPtr SendMessage(IntPtr hwnd, int message, IntPtr wparam, IntPtr lparam);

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
        _root.Children.Add(_model.SignedIn ? Shell() : Login());
    }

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
        var dock = new DockPanel();
        if (_model.Editor == null)
        {
            var rail = Chrome.Bar();
            DockPanel.SetDock(rail, Dock.Left);
            rail.Children.Add(Chrome.Icon("\uE700", "Menú", OpenMenu));
            rail.Children.Add(Chrome.Icon("\uE898", "Subir", _model.Upload, color: null));
            rail.Children.Add(Chrome.Icon("\uE724", "Enviar logs", _model.SendLogs));
            dock.Children.Add(rail);
        }
        var host = new Grid();
        var notice = Chrome.Note(_model.Notice);
        _notice = notice;
        notice.HorizontalAlignment = HorizontalAlignment.Center;
        notice.VerticalAlignment = VerticalAlignment.Top;
        notice.Margin = new Thickness(16);
        Panel.SetZIndex(notice, 3);
        var page = Page();
        host.Children.Add(page);
        host.Children.Add(notice);
        dock.Children.Add(host);
        return dock;
    }

    UIElement Page()
    {
        if (_model.Current == Dest.Clases && _model.Editor != null)
            return new EditorView(_model, _model.Editor);
        return _model.Current switch
        {
            Dest.Clases => new ClasesView(_model),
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
            _ => new ClasesView(_model),
        };
    }

    public void ShowMenu() => OpenMenu();

    void OpenMenu()
    {
        var menu = new Window
        {
            Title = _model.SessionLabel,
            Width = 320,
            Height = 560,
            Owner = this,
            WindowStartupLocation = WindowStartupLocation.CenterOwner,
            Content = MenuBody(),
        };
        menu.ShowDialog();
    }

    UIElement MenuBody()
    {
        var stack = new StackPanel { Margin = new Thickness(16) };
        stack.Children.Add(new TextBlock { Text = _model.SessionLabel, FontSize = 16, Margin = new Thickness(0, 0, 0, 12) });
        foreach (Dest dest in Enum.GetValues<Dest>())
        {
            if (!DestRules.Allowed(dest, _model.Role)) continue;
            var item = dest;
            stack.Children.Add(Chrome.Word(DestRules.Label(item), () =>
            {
                _model.GoDest(item);
                CloseMenus();
            }));
        }
        stack.Children.Add(Chrome.Word(_model.Dark ? "Tema claro" : "Tema oscuro", () =>
        {
            _model.ToggleTheme();
            CloseMenus();
        }));
        stack.Children.Add(Chrome.Word("Subir", () => { _model.Upload(); CloseMenus(); }));
        stack.Children.Add(Chrome.Word("Enviar logs", () => { _model.SendLogs(); CloseMenus(); }));
        stack.Children.Add(Chrome.Word("Salir", () => { _model.Logout(); CloseMenus(); }));
        return new ScrollViewer { Content = stack };
    }

    void CloseMenus()
    {
        foreach (Window window in Application.Current.Windows)
        {
            if (window != this) window.Close();
        }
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
}
