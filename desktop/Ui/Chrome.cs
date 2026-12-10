using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;

namespace Homeschool;

public interface ILiveView
{
    void Pull();
}

public static class Chrome
{
    public const double Rail = 72;
    static readonly SolidColorBrush Ink = Freeze(Color.FromRgb(27, 25, 22));
    static readonly SolidColorBrush Paper = Freeze(Color.FromRgb(244, 241, 234));
    static readonly SolidColorBrush Line = Freeze(Color.FromRgb(200, 194, 180));
    static readonly SolidColorBrush QuietOn = Freeze(Color.FromRgb(232, 224, 208));
    static readonly ControlTemplate ButtonFace = Face(typeof(Button));
    static readonly ControlTemplate TextFace = Field(typeof(TextBox));
    static readonly ControlTemplate SecretFace = Field(typeof(PasswordBox));

    public static Button Icon(string glyph, string tip, Action click, bool on = false, Brush? color = null)
    {
        var button = new Button
        {
            Content = new TextBlock
            {
                Text = glyph,
                FontFamily = new FontFamily("Segoe MDL2 Assets"),
                FontSize = 16,
                HorizontalAlignment = HorizontalAlignment.Center,
                VerticalAlignment = VerticalAlignment.Center,
                Foreground = color ?? Ink,
            },
            Width = 40,
            Height = 40,
            Margin = new Thickness(0, 4, 0, 0),
            ToolTip = tip,
            Background = on ? QuietOn : Brushes.Transparent,
            Foreground = Ink,
            BorderBrush = Brushes.Transparent,
            BorderThickness = new Thickness(0),
            Padding = new Thickness(0),
            Cursor = System.Windows.Input.Cursors.Hand,
            FocusVisualStyle = null,
            Template = ButtonFace,
        };
        button.Click += (_, _) => click();
        return button;
    }

    public static Button Word(string text, Action click, bool enabled = true)
    {
        var button = new Button
        {
            Content = text,
            Height = 36,
            Margin = new Thickness(0, 4, 4, 0),
            Padding = new Thickness(12, 0, 12, 0),
            HorizontalAlignment = HorizontalAlignment.Left,
            IsEnabled = enabled,
            Background = Brushes.White,
            Foreground = Ink,
            BorderBrush = Line,
            BorderThickness = new Thickness(1),
            Cursor = System.Windows.Input.Cursors.Hand,
            FocusVisualStyle = null,
            Template = ButtonFace,
        };
        button.Click += (_, _) => click();
        return button;
    }

    public static Button Primary(string text, Action click)
    {
        var button = Word(text, click);
        button.Background = Ink;
        button.Foreground = Paper;
        button.BorderBrush = Ink;
        button.Height = 40;
        button.HorizontalAlignment = HorizontalAlignment.Stretch;
        button.HorizontalContentAlignment = HorizontalAlignment.Center;
        button.Margin = new Thickness(0, 16, 0, 0);
        return button;
    }

    public static TextBox Box(string label, string value = "")
    {
        var box = new TextBox
        {
            Text = value,
            Height = 40,
            Margin = new Thickness(0, 4, 0, 0),
            Tag = label,
            ToolTip = label,
        };
        Dress(box, TextFace);
        return box;
    }

    public static PasswordBox Secret()
    {
        var box = new PasswordBox { Height = 40, Margin = new Thickness(0, 4, 0, 0) };
        Dress(box, SecretFace);
        return box;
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
            BorderBrush = new SolidColorBrush(Color.FromRgb(200, 194, 180)),
            BorderThickness = new Thickness(1),
            Padding = new Thickness(12),
            Margin = new Thickness(0, 8, 0, 0),
        };
    }

    public static StackPanel Bar() => new()
    {
        Width = Rail,
        Background = Brushes.White,
    };

    public static ScrollViewer Side(UIElement child) => new()
    {
        Content = child,
        VerticalScrollBarVisibility = ScrollBarVisibility.Auto,
        HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled,
    };

    static void Dress(Control box, ControlTemplate template)
    {
        box.Background = Brushes.White;
        box.Foreground = Ink;
        box.BorderBrush = Line;
        box.BorderThickness = new Thickness(1);
        box.Padding = new Thickness(10, 0, 10, 0);
        box.VerticalContentAlignment = VerticalAlignment.Center;
        box.FocusVisualStyle = null;
        box.Template = template;
    }

    static ControlTemplate Face(Type type)
    {
        var border = new FrameworkElementFactory(typeof(Border));
        border.SetValue(Border.BackgroundProperty, new TemplateBindingExtension(Control.BackgroundProperty));
        border.SetValue(Border.BorderBrushProperty, new TemplateBindingExtension(Control.BorderBrushProperty));
        border.SetValue(Border.BorderThicknessProperty, new TemplateBindingExtension(Control.BorderThicknessProperty));
        border.SetValue(Border.CornerRadiusProperty, new CornerRadius(4));
        var content = new FrameworkElementFactory(typeof(ContentPresenter));
        content.SetValue(FrameworkElement.HorizontalAlignmentProperty, new TemplateBindingExtension(Control.HorizontalContentAlignmentProperty));
        content.SetValue(FrameworkElement.VerticalAlignmentProperty, VerticalAlignment.Center);
        content.SetValue(FrameworkElement.MarginProperty, new TemplateBindingExtension(Control.PaddingProperty));
        border.AppendChild(content);
        return new ControlTemplate(type) { VisualTree = border };
    }

    static ControlTemplate Field(Type type)
    {
        var border = new FrameworkElementFactory(typeof(Border));
        border.SetValue(Border.BackgroundProperty, new TemplateBindingExtension(Control.BackgroundProperty));
        border.SetValue(Border.BorderBrushProperty, new TemplateBindingExtension(Control.BorderBrushProperty));
        border.SetValue(Border.BorderThicknessProperty, new TemplateBindingExtension(Control.BorderThicknessProperty));
        border.SetValue(Border.CornerRadiusProperty, new CornerRadius(4));
        var host = new FrameworkElementFactory(typeof(ScrollViewer));
        host.Name = "PART_ContentHost";
        host.SetValue(FrameworkElement.MarginProperty, new Thickness(10, 8, 10, 8));
        border.AppendChild(host);
        return new ControlTemplate(type) { VisualTree = border };
    }

    static SolidColorBrush Freeze(Color color)
    {
        var brush = new SolidColorBrush(color);
        brush.Freeze();
        return brush;
    }
}
