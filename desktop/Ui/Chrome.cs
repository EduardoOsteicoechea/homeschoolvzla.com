using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;

namespace Homeschool;

public interface ILiveView
{
    void Pull();
}

public interface IPageTools
{
    event Action? ToolsChanged;
    void FillTools(Panel host);
    void FillCenter(Panel host);
    bool HasDynamicMenu => true;
}

public static class Chrome
{
    public const double Rail = 72;

    public static readonly ControlTemplate Bare = BareTemplate();

    public static Button Icon(string glyph, string tip, Action click, bool on = false, Brush? color = null)
    {
        var button = new Button
        {
            Content = glyph,
            FontFamily = new FontFamily("Segoe MDL2 Assets"),
            FontSize = 16,
            FontWeight = on ? FontWeights.Bold : FontWeights.Normal,
            Width = 40,
            Height = 40,
            Margin = new Thickness(0, 4, 0, 0),
            Padding = new Thickness(0),
            HorizontalAlignment = HorizontalAlignment.Center,
            HorizontalContentAlignment = HorizontalAlignment.Center,
            VerticalContentAlignment = VerticalAlignment.Center,
            ToolTip = tip,
            Background = Brushes.Transparent,
            BorderBrush = color ?? Brushes.Black,
            BorderThickness = new Thickness(0, 0, 0, on ? 3 : 0),
            Foreground = color ?? Brushes.Black,
            Template = Bare,
        };
        button.Click += (_, _) => click();
        return button;
    }

    public static Button Word(string text, Action click, bool enabled = true, bool on = false, bool plain = false)
    {
        var button = new Button
        {
            Content = text,
            MinHeight = 32,
            Margin = new Thickness(0, 4, 4, 0),
            Padding = new Thickness(8, 2, 8, 2),
            HorizontalAlignment = HorizontalAlignment.Left,
            HorizontalContentAlignment = HorizontalAlignment.Center,
            VerticalContentAlignment = VerticalAlignment.Center,
            IsEnabled = enabled,
            FontWeight = on ? FontWeights.Bold : FontWeights.Normal,
        };
        if (plain)
        {
            button.Background = Brushes.Transparent;
            button.BorderBrush = Brushes.Black;
            button.BorderThickness = new Thickness(0, 0, 0, on ? 3 : 0);
            button.Foreground = Brushes.Black;
            button.Template = Bare;
        }
        button.Click += (_, _) => click();
        return button;
    }

    public static Button Nav(string glyph, string text, Action click, bool on = false)
    {
        var icon = new TextBlock
        {
            Text = glyph,
            FontFamily = new FontFamily("Segoe MDL2 Assets"),
            FontSize = 16,
            Width = 22,
            Margin = new Thickness(0, 0, 8, 0),
            VerticalAlignment = VerticalAlignment.Center,
            Foreground = Brushes.Black,
        };
        var label = new TextBlock
        {
            Text = text,
            VerticalAlignment = VerticalAlignment.Center,
            Foreground = Brushes.Black,
            FontWeight = on ? FontWeights.Bold : FontWeights.Normal,
        };
        var row = new StackPanel { Orientation = Orientation.Horizontal };
        row.Children.Add(icon);
        row.Children.Add(label);
        var button = new Button
        {
            Content = row,
            MinHeight = 32,
            Margin = new Thickness(0, 4, 0, 0),
            Padding = new Thickness(8, 2, 8, 2),
            HorizontalAlignment = HorizontalAlignment.Stretch,
            HorizontalContentAlignment = HorizontalAlignment.Left,
            VerticalContentAlignment = VerticalAlignment.Center,
            FontWeight = on ? FontWeights.Bold : FontWeights.Normal,
            Background = Brushes.Transparent,
            BorderBrush = Brushes.Black,
            BorderThickness = new Thickness(0, 0, 0, on ? 3 : 0),
            Foreground = Brushes.Black,
            Template = Bare,
        };
        button.Click += (_, _) => click();
        return button;
    }

    static ControlTemplate BareTemplate()
    {
        var border = new FrameworkElementFactory(typeof(Border));
        border.SetValue(Border.BackgroundProperty, new TemplateBindingExtension(Control.BackgroundProperty));
        border.SetValue(Border.BorderBrushProperty, new TemplateBindingExtension(Control.BorderBrushProperty));
        border.SetValue(Border.BorderThicknessProperty, new TemplateBindingExtension(Control.BorderThicknessProperty));
        border.SetValue(Border.PaddingProperty, new TemplateBindingExtension(Control.PaddingProperty));
        var face = new FrameworkElementFactory(typeof(ContentPresenter));
        face.SetValue(ContentPresenter.HorizontalAlignmentProperty, new TemplateBindingExtension(Control.HorizontalContentAlignmentProperty));
        face.SetValue(ContentPresenter.VerticalAlignmentProperty, new TemplateBindingExtension(Control.VerticalContentAlignmentProperty));
        border.AppendChild(face);
        return new ControlTemplate(typeof(Button)) { VisualTree = border };
    }

    public static Button Primary(string text, Action click)
    {
        var button = Word(text, click);
        button.MinHeight = 32;
        button.HorizontalAlignment = HorizontalAlignment.Stretch;
        button.HorizontalContentAlignment = HorizontalAlignment.Center;
        button.Margin = new Thickness(0, 12, 0, 0);
        return button;
    }

    public static TextBox Box(string label, string value = "")
    {
        return new TextBox
        {
            Text = value,
            MinHeight = 28,
            Margin = new Thickness(0, 4, 0, 0),
            Tag = label,
            ToolTip = label,
        };
    }

    public static PasswordBox Secret()
    {
        return new PasswordBox { MinHeight = 28, Margin = new Thickness(0, 4, 0, 0) };
    }

    public static TextBlock Note(string text) => new()
    {
        Text = text,
        TextWrapping = TextWrapping.Wrap,
        Margin = new Thickness(0, 12, 0, 0),
    };

    public static Border Card(string title, string body)
    {
        var stack = new StackPanel();
        stack.Children.Add(new TextBlock { Text = title, FontWeight = FontWeights.Bold });
        if (body.Length > 0)
            stack.Children.Add(new TextBlock { Text = body, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 4, 0, 0) });
        return new Border
        {
            Child = stack,
            BorderBrush = Brushes.Gray,
            BorderThickness = new Thickness(1),
            Padding = new Thickness(12),
            Margin = new Thickness(0, 8, 0, 0),
        };
    }

    public static Border ComparisonLesson(LessonCard lesson, Action? open = null)
    {
        var lines = new List<string> { lesson.Tema, lesson.Topic };
        lines.AddRange(lesson.Activities);
        lines.Add(lesson.CanDo);
        if (!lesson.HasSheet) lines.Add("La hoja de esta clase todavía no está.");
        var card = Card($"Día {lesson.PlanDay} · {lesson.Label}",
            string.Join("\n", lines.Where(text => !string.IsNullOrWhiteSpace(text))));
        card.Width = 260;
        if (lesson.HasSheet && open != null && card.Child is StackPanel panel)
            panel.Children.Add(Word("Abrir clase", open));
        return card;
    }

    public static StackPanel Bar() => new() { Width = Rail };

    public static ScrollViewer Side(UIElement child) => new()
    {
        Content = child,
        VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
        HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
    };
}
